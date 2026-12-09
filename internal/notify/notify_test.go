package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanyoshida/hub_portal/internal/testutil/pgtest"
)

var (
	admin = Sender{Kind: FromAdmin, ID: "sub-ana", Name: "Ana Admin"}
	carla = Viewer{Subject: "sub-carla", Groups: []string{"veterinarios"}}
	bruno = Viewer{Subject: "sub-bruno", Groups: []string{"time-pets"}}
)

func withSystems(v Viewer, ids ...string) Viewer { v.Systems = ids; return v }

func TestNormalize(t *testing.T) {
	pets := Sender{Kind: FromSystem, ID: "sys", Name: "Cadastro de Pets", SystemID: "sys", Route: "cadastro-pets"}
	cases := []struct {
		name   string
		from   Sender
		d      Draft
		fields []string
	}{
		{"admin para todos", admin, Draft{Title: " Manutenção ", Audience: ToAll, Link: "/"}, nil},
		{"admin sem título", admin, Draft{Audience: ToAll}, []string{"title"}},
		{"título longo", admin, Draft{Title: strings.Repeat("a", 121), Audience: ToAll}, []string{"title"}},
		{"texto longo", admin, Draft{Title: "x", Body: strings.Repeat("a", 2001), Audience: ToAll}, []string{"body"}},
		{"link externo", admin, Draft{Title: "x", Audience: ToAll, Link: "https://exemplo.com"}, []string{"link"}},
		{"link //", admin, Draft{Title: "x", Audience: ToAll, Link: "//exemplo.com/x"}, []string{"link"}},
		{"grupos vazios", admin, Draft{Title: "x", Audience: ToGroups, Groups: []string{" ", ""}}, []string{"groups"}},
		{"admin para pessoas", admin, Draft{Title: "x", Audience: ToPeople, Subjects: []string{"a"}}, []string{"audience"}},
		{"sistema para usuários", pets, Draft{Title: "x", Audience: ToUsers, Link: "/pets/1?aba=vacinas"}, nil},
		{"sistema link na raiz", pets, Draft{Title: "x", Audience: ToUsers, Link: "/"}, nil},
		{"sistema link de outro endereço", pets, Draft{Title: "x", Audience: ToUsers, Link: "https://agenda.sistemas.empresa/"}, []string{"link"}},
		{"sistema link //", pets, Draft{Title: "x", Audience: ToUsers, Link: "//outro.site/"}, []string{"link"}},
		{"sistema link do Hub", pets, Draft{Title: "x", Audience: ToUsers, Link: "/_hub/sair"}, []string{"link"}},
		{"sistema link /_hub", pets, Draft{Title: "x", Audience: ToUsers, Link: "/_hub"}, []string{"link"}},
		{"sistema para grupos", pets, Draft{Title: "x", Audience: ToGroups, Groups: []string{"g"}}, []string{"audience"}},
		{"pessoas demais", pets, Draft{Title: "x", Audience: ToPeople, Subjects: manySubjects(101)}, []string{"subjects"}},
		{"sem pessoas", pets, Draft{Title: "x", Audience: ToPeople}, []string{"subjects"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := c.d
			errs := d.Normalize(c.from)
			if len(errs) != len(c.fields) {
				t.Fatalf("erros = %v, esperava %v", errs, c.fields)
			}
			for _, f := range c.fields {
				if errs[f] == "" {
					t.Fatalf("faltou erro em %s: %v", f, errs)
				}
			}
		})
	}
	d := Draft{Title: "  x ", Audience: ToGroups, Groups: []string{"/veterinarios", "veterinarios", " time-pets "}}
	d.Normalize(admin)
	if d.Title != "x" || len(d.Groups) != 2 || d.Groups[0] != "veterinarios" {
		t.Fatalf("normalizado = %+v", d)
	}
}

func manySubjects(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "sub-" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + time.Duration(i).String()
	}
	return out
}

// contract runs the same rules against any Store. age makes a notification
// older than it is.
func contract(t *testing.T, s Store, sysA, sysB string, age func(id int64, d time.Duration)) {
	ctx := context.Background()
	send := func(from Sender, d Draft) Notification {
		t.Helper()
		if errs := d.Normalize(from); len(errs) > 0 {
			t.Fatalf("rascunho inválido: %v", errs)
		}
		n, err := s.Insert(ctx, from, d)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	sees := func(v Viewer, n Notification) bool {
		t.Helper()
		ok, err := s.Visible(ctx, v, n.ID)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	petsA := Sender{Kind: FromSystem, ID: sysA, Name: "Cadastro de Pets", SystemID: sysA, Route: "cadastro-pets"}

	all := send(admin, Draft{Title: "Manutenção", Audience: ToAll})
	vets := send(admin, Draft{Title: "Só veterinários", Audience: ToGroups, Groups: []string{"veterinarios"}, Urgent: true})
	users := send(petsA, Draft{Title: "Para todos do pets", Audience: ToUsers})
	onlyCarla := send(petsA, Draft{Title: "Só para carla", Audience: ToPeople, Subjects: []string{"sub-carla"}, Urgent: true})

	c, cNoAccess, b := withSystems(carla, sysA), withSystems(carla, sysB), withSystems(bruno, sysA)
	checks := []struct {
		name string
		v    Viewer
		n    Notification
		want bool
	}{
		{"todos: carla", c, all, true},
		{"todos: bruno", b, all, true},
		{"grupo: carla é", c, vets, true},
		{"grupo: bruno não é", b, vets, false},
		{"usuários do sistema: com acesso", c, users, true},
		{"usuários do sistema: sem acesso", cNoAccess, users, false},
		{"pessoa: carla com acesso", c, onlyCarla, true},
		{"pessoa: carla sem acesso", cNoAccess, onlyCarla, false},
		{"pessoa: bruno", b, onlyCarla, false},
	}
	for _, ch := range checks {
		if got := sees(ch.v, ch.n); got != ch.want {
			t.Errorf("%s: %v, esperava %v", ch.name, got, ch.want)
		}
	}

	st, err := s.State(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if st.Unread != 4 || len(st.Recent) != 4 || st.Recent[0].ID != onlyCarla.ID || len(st.Urgent) != 2 || st.Urgent[0].ID != vets.ID {
		t.Fatalf("estado de carla = %+v", st)
	}
	if ok, _ := s.MarkRead(ctx, b, onlyCarla.ID); ok {
		t.Fatal("bruno não pode marcar o que não vê")
	}
	if ok, _ := s.MarkRead(ctx, c, vets.ID); !ok {
		t.Fatal("carla marca a dela")
	}
	st, _ = s.State(ctx, c)
	if st.Unread != 3 || len(st.Urgent) != 1 || st.Urgent[0].ID != onlyCarla.ID {
		t.Fatalf("depois de ler = %+v", st)
	}
	if st, _ := s.State(ctx, b); st.Unread != 2 {
		t.Fatalf("a leitura de carla não muda a de bruno: %+v", st)
	}
	if err := s.MarkAllRead(ctx, c); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.State(ctx, c); st.Unread != 0 || len(st.Urgent) != 0 || !st.Recent[0].Read {
		t.Fatalf("depois de ler todas = %+v", st)
	}

	age(all.ID, 91*24*time.Hour)
	if sees(b, all) {
		t.Fatal("notificações de mais de 90 dias somem")
	}
	list, _ := s.List(ctx, b, 50)
	if len(list) != 1 || list[0].ID != users.ID {
		t.Fatalf("lista de bruno = %+v", list)
	}
}

func TestMemoryStore(t *testing.T) {
	s := NewMemory()
	events, stop := s.Broker().Subscribe()
	defer stop()
	offsets := map[int64]time.Duration{}
	base := time.Now()
	s.now = func() time.Time { return base }
	contract(t, s, "sys-a", "sys-b", func(id int64, d time.Duration) {
		offsets[id] = d
		for i := range s.items {
			if s.items[i].n.ID == id {
				s.items[i].n.CreatedAt = base.Add(-d)
			}
		}
	})
	if e := <-events; e.Type != EventNew {
		t.Fatalf("primeiro evento = %+v", e)
	}
}

func pgStore(t *testing.T) (*PG, *pgxpool.Pool, string, string) {
	pool := pgtest.New(t)
	var a, b string
	for _, route := range []string{"cadastro-pets", "agenda"} {
		var id string
		if err := pool.QueryRow(context.Background(), `INSERT INTO systems (name, route, internal_address, status, owner_group)
			VALUES ($1, $1, 'x.ns.svc:80', 'approved', 'time-pets') RETURNING id`, route).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if a == "" {
			a = id
		} else {
			b = id
		}
	}
	return NewPG(pool), pool, a, b
}

func TestPostgresStore(t *testing.T) {
	s, pool, a, b := pgStore(t)
	contract(t, s, a, b, func(id int64, d time.Duration) {
		if _, err := pool.Exec(context.Background(), `UPDATE notifications SET created_at = now() - $2::interval WHERE id = $1`, id, d.String()); err != nil {
			t.Fatal(err)
		}
	})
}

// TestEventsReachOtherProcesses: what one process writes reaches the streams
// of another through the Postgres channel.
func TestEventsReachOtherProcesses(t *testing.T) {
	writer, pool, a, _ := pgStore(t)
	reader := NewPG(pool) // another "replica" on the same database
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, stop := reader.Broker().Subscribe()
	defer stop()
	go reader.Listen(ctx)
	next := func() Event {
		t.Helper()
		select {
		case e := <-events:
			return e
		case <-time.After(5 * time.Second):
			t.Fatal("nenhum evento em 5s")
			return Event{}
		}
	}
	if e := next(); e.Type != EventResync {
		t.Fatalf("ao conectar a escuta pede atualização: %+v", e)
	}
	n, err := writer.Insert(ctx, admin, Draft{Title: "Oi", Audience: ToAll})
	if err != nil {
		t.Fatal(err)
	}
	if e := next(); e.Type != EventNew || e.ID != n.ID {
		t.Fatalf("evento da nova = %+v", e)
	}
	if _, err := writer.MarkRead(ctx, withSystems(carla, a), n.ID); err != nil {
		t.Fatal(err)
	}
	if e := next(); e.Type != EventRead || e.Subject != "sub-carla" {
		t.Fatalf("evento da leitura = %+v", e)
	}
}

func TestBrokerNeverBlocks(t *testing.T) {
	b := NewBroker()
	ch, stop := b.Subscribe()
	defer stop()
	for i := range 200 {
		b.Publish(Event{Type: EventNew, ID: int64(i)})
	}
	var last Event
	for len(ch) > 0 {
		last = <-ch
	}
	if last.Type != EventResync {
		t.Fatalf("quem não acompanha recebe um pedido de atualização, veio %+v", last)
	}
}
