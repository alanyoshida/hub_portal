package notify

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"
)

// Memory is the store of the local emulator: the same rules, nothing kept.
type Memory struct {
	mu     sync.Mutex
	next   int64
	items  []memItem
	reads  map[int64]map[string]bool
	broker *Broker
	now    func() time.Time
}

type memItem struct {
	n        Notification
	subjects []string
}

func NewMemory() *Memory {
	return &Memory{reads: map[int64]map[string]bool{}, broker: NewBroker(), now: time.Now}
}

func (s *Memory) Broker() *Broker { return s.broker }

func (s *Memory) Insert(_ context.Context, from Sender, d Draft) (Notification, error) {
	s.mu.Lock()
	s.next++
	n := Notification{ID: s.next, CreatedAt: s.now(), SenderKind: from.Kind, SenderName: from.Name, SystemID: from.SystemID,
		Title: d.Title, Body: d.Body, Link: d.Link, Urgent: d.Urgent, Audience: d.Audience, Groups: d.Groups, SystemRoute: from.Route}
	if from.Kind != FromSystem {
		n.SystemID, n.SystemRoute = "", ""
	}
	s.items = append(s.items, memItem{n: n, subjects: slices.Clone(d.Subjects)})
	s.mu.Unlock()
	s.broker.Publish(Event{Type: EventNew, ID: n.ID})
	return n, nil
}

func (s *Memory) sees(v Viewer, it memItem) bool {
	n := it.n
	if s.now().Sub(n.CreatedAt) > Window {
		return false
	}
	switch n.SenderKind {
	case FromAdmin:
		return n.Audience == ToAll || slices.ContainsFunc(n.Groups, func(g string) bool { return slices.Contains(v.Groups, g) })
	case FromSystem:
		return slices.Contains(v.Systems, n.SystemID) && (n.Audience == ToUsers || slices.Contains(it.subjects, v.Subject))
	}
	return false
}

// visibleLocked lists what v sees, newest first, with her read marks.
func (s *Memory) visibleLocked(v Viewer) []Notification {
	var out []Notification
	for _, it := range s.items {
		if s.sees(v, it) {
			n := it.n
			n.Read = s.reads[n.ID][v.Subject]
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

func (s *Memory) List(_ context.Context, v Viewer, limit int) ([]Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.visibleLocked(v)
	if all == nil {
		all = []Notification{}
	}
	return all[:min(limit, len(all))], nil
}

func (s *Memory) State(ctx context.Context, v Viewer) (State, error) {
	s.mu.Lock()
	all := s.visibleLocked(v)
	s.mu.Unlock()
	st := State{Recent: all[:min(RecentInState, len(all))], Urgent: []Notification{}}
	if st.Recent == nil {
		st.Recent = []Notification{}
	}
	for i := len(all) - 1; i >= 0; i-- { // oldest first
		if !all[i].Read {
			st.Unread++
			if all[i].Urgent && len(st.Urgent) < 5 {
				st.Urgent = append(st.Urgent, all[i])
			}
		}
	}
	return st, nil
}

func (s *Memory) Visible(_ context.Context, v Viewer, id int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.items {
		if it.n.ID == id {
			return s.sees(v, it), nil
		}
	}
	return false, nil
}

func (s *Memory) MarkRead(ctx context.Context, v Viewer, id int64) (bool, error) {
	ok, _ := s.Visible(ctx, v, id)
	if !ok {
		return false, nil
	}
	s.mu.Lock()
	s.markLocked(id, v.Subject)
	s.mu.Unlock()
	s.broker.Publish(Event{Type: EventRead, Subject: v.Subject})
	return true, nil
}

func (s *Memory) markLocked(id int64, subject string) {
	if s.reads[id] == nil {
		s.reads[id] = map[string]bool{}
	}
	s.reads[id][subject] = true
}

func (s *Memory) MarkAllRead(_ context.Context, v Viewer) error {
	s.mu.Lock()
	for _, n := range s.visibleLocked(v) {
		s.markLocked(n.ID, v.Subject)
	}
	s.mu.Unlock()
	s.broker.Publish(Event{Type: EventRead, Subject: v.Subject})
	return nil
}
