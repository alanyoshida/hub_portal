package gateway

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// catalogTTL bounds how long a system disabled in the admin keeps receiving
// traffic, and how long a newly approved one takes to start.
const catalogTTL = 5 * time.Second

type catalogEntry struct {
	ID     string
	Name   string
	Route  string
	Target *url.URL
	// Store is empty for a system approved before stores existed; nobody
	// can enter it until it gets one.
	Store       string
	Permissions []string
}

type catalog struct {
	pool *pgxpool.Pool

	mu      sync.Mutex
	byRoute map[string]catalogEntry
	loaded  time.Time
}

func (c *catalog) lookup(ctx context.Context, route string) (catalogEntry, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byRoute == nil || time.Since(c.loaded) > catalogTTL {
		m, err := c.load(ctx)
		if err != nil {
			return catalogEntry{}, false, err
		}
		c.byRoute, c.loaded = m, time.Now()
	}
	e, ok := c.byRoute[route]
	return e, ok, nil
}

func (c *catalog) load(ctx context.Context) (map[string]catalogEntry, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT s.id, s.name, s.route, s.internal_address, coalesce(s.fga_store_id, ''),
		       coalesce((SELECT permissions FROM permission_models m WHERE m.system_id = s.id ORDER BY version DESC LIMIT 1), '{}')
		FROM systems s WHERE s.status = 'approved'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]catalogEntry{}
	for rows.Next() {
		var e catalogEntry
		var addr string
		if err := rows.Scan(&e.ID, &e.Name, &e.Route, &addr, &e.Store, &e.Permissions); err != nil {
			return nil, err
		}
		if e.Target, err = url.Parse("http://" + addr); err != nil {
			continue
		}
		m[e.Route] = e
	}
	return m, rows.Err()
}

// firstSegment returns "cadastro-pets" for "/cadastro-pets/pets/7".
func firstSegment(path string) string {
	path = strings.TrimPrefix(path, "/")
	if i := strings.IndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return path
}
