// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package postgres

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// A group is the processes at one database, and in which order they had the turn.
type group struct {
	t   *testing.T
	url string

	mu      sync.Mutex
	took    []string
	serving map[string]bool
	overlap bool // whether two may serve for a moment
}

func newGroup(t *testing.T, url string) *group {
	return &group{t: t, url: url, serving: map[string]bool{}}
}

// A process takes its turns as `wallfacer web` does, until it is ended.
type process struct {
	name    string
	end     func()
	waited  atomic.Int32 // how often it was not its turn
	refused atomic.Value // why, the last time
}

func (g *group) start(name string) *process {
	g.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	p, done, turns := &process{name: name}, make(chan struct{}), NewTurns(g.url)
	p.end = func() { cancel(); <-done }
	g.t.Cleanup(p.end)
	go func() {
		defer close(done)
		for turns.Take(ctx, func(why error) { p.refused.Store(why); p.waited.Add(1) }) == nil {
			g.mu.Lock()
			if len(g.serving) != 0 && !g.overlap {
				g.t.Errorf("%s serves while %v does", name, g.serving)
			}
			g.serving[name], g.took = true, append(g.took, name)
			g.mu.Unlock()
			why := turns.Keep(ctx)
			if why == nil {
				g.t.Errorf("%s stops without a reason", name)
			}
			g.mu.Lock()
			delete(g.serving, name)
			g.mu.Unlock()
			turns.GiveBack(ctx)
		}
	}()
	return p
}

// serves waits until processes have had the turn in this order, the last one still has it, and
// the others have been told several times since that it is not theirs.
func (g *group) serves(order []string, others ...*process) {
	g.t.Helper()
	last := order[len(order)-1]
	state := func() (took []string, alone bool) {
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.Clone(g.took), len(g.serving) == 1 && g.serving[last]
	}
	waittest.For(g.t, 20*time.Second, func() bool {
		took, alone := state()
		return len(took) >= len(order) && alone
	})
	for _, p := range others {
		before := p.waited.Load()
		waittest.For(g.t, 20*time.Second, func() bool { return p.waited.Load() >= before+3 })
		if why, ok := p.refused.Load().(error); !ok || !errors.Is(why, ErrAnother) {
			g.t.Errorf("%s stands by because of %v", p.name, why)
		}
	}
	if took, alone := state(); !slices.Equal(took, order) || !alone {
		g.t.Fatalf("the turn went to %v, want %v, and the last one alone still has it", took, order)
	}
}

// Each that starts gets the turn, once, also when others wait already.
func TestTurns_TheNewestServes(t *testing.T) {
	t.Parallel()
	g := newGroup(t, postgrestest.URL(t))
	a := g.start("a")
	g.serves([]string{"a"})
	b := g.start("b")
	g.serves([]string{"a", "b"}, a)
	c := g.start("c")
	g.serves([]string{"a", "b", "c"}, a, b)

	a.end()
	c.end()
	g.serves([]string{"a", "b", "c", "b"})
	b.end()
	g.start("d")
	g.serves([]string{"a", "b", "c", "b", "d"})
}

// Two that start at one moment do not take the turn from each other for ever.
func TestTurns_SeveralStartAtOnce(t *testing.T) {
	t.Parallel()
	g := newGroup(t, postgrestest.URL(t))
	all := []*process{g.start("a"), g.start("b"), g.start("c"), g.start("d")}
	settled := func() []*process {
		before := make([]int32, len(all))
		for i, p := range all {
			before[i] = p.waited.Load()
		}
		var waiting []*process
		waittest.For(t, 20*time.Second, func() bool {
			waiting = nil
			for i, p := range all {
				if p.waited.Load() >= before[i]+3 {
					waiting = append(waiting, p)
				}
			}
			return len(waiting) == len(all)-1
		})
		return waiting
	}
	settled()
	g.mu.Lock()
	order := slices.Clone(g.took)
	g.mu.Unlock()
	if len(order) == 0 || len(order) > len(all) {
		t.Fatalf("the turn went to %v", order)
	}
	g.serves(order, settled()...)
}

// The turn is lost with the connection. Whoever is faster has it then, and keeps it: the
// other one does not ask for it.
func TestTurns_ALostConnection(t *testing.T) {
	t.Parallel()
	g := newGroup(t, postgrestest.URL(t))
	a := g.start("a")
	g.serves([]string{"a"})
	b := g.start("b")
	g.serves([]string{"a", "b"}, a)

	conn, err := pgx.Connect(t.Context(), g.url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	// The database frees the lock before b can know of it.
	g.mu.Lock()
	g.overlap = true
	g.mu.Unlock()
	var ended bool
	if err := conn.QueryRow(t.Context(), "SELECT pg_terminate_backend(pid) FROM pg_locks JOIN pg_database d ON d.oid = database WHERE datname = current_database() AND locktype = 'advisory' AND objsubid = 2 AND objid = 0").Scan(&ended); err != nil || !ended {
		t.Fatalf("the connection of b was not ended: %v", err)
	}
	next := ""
	waittest.For(t, 20*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(g.took) > 2 {
			next = g.took[2]
		}
		return next != ""
	})
	g.serves([]string{"a", "b", next}, map[string]*process{"a": b, "b": a}[next])
}

// A process that comes back is newer than the one that serves in its place, and does not take
// the turn from it: it has had its own.
func TestTurns_WhoComesBackWaits(t *testing.T) {
	t.Parallel()
	dsn := postgrestest.URL(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	older, newer := NewTurns(dsn), NewTurns(dsn)
	defer older.GiveBack(ctx)
	if err := older.Take(ctx, func(error) {}); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- newer.Take(ctx, func(error) {}) }()
	if why := older.Keep(ctx); !errors.Is(why, ErrAnother) {
		t.Fatalf("the older one stops, because %v", why)
	}
	older.GiveBack(ctx)
	if err := <-waited; err != nil {
		t.Fatal(err)
	}
	newer.GiveBack(ctx)

	if err := older.Take(ctx, func(error) {}); err != nil {
		t.Fatal(err)
	}
	go func() {
		times := 0
		waited <- newer.Take(ctx, func(error) {
			if times++; times == 3 {
				cancel()
			}
		})
	}()
	if why := older.Keep(ctx); !errors.Is(why, context.Canceled) {
		t.Errorf("the older one stops, because %v", why)
	}
	if err := <-waited; !errors.Is(err, context.Canceled) {
		t.Errorf("the newer one has the turn, too: %v", err)
	}
}

// Two servers can share a database, each with its tables in a schema.
func TestTurns_OfTwoServersInOneDatabase(t *testing.T) {
	t.Parallel()
	address := postgrestest.URL(t)
	conn, err := pgx.Connect(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, name := range []string{"one", "two"} {
		if _, err := conn.Exec(t.Context(), "CREATE SCHEMA "+name); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		q.Set("search_path", name)
		u.RawQuery = q.Encode()
		g := newGroup(t, u.String())
		g.start(name)
		g.serves([]string{name})
	}
}

// A database that is away is the reason that is given, for as long as it is.
func TestTurns_WithoutTheDatabase(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	heard := 0
	err := NewTurns("postgres://u:p@127.0.0.1:1/wallfacer").Take(ctx, func(why error) {
		if errors.Is(why, ErrAnother) {
			t.Errorf("it says that another one serves: %v", why)
		}
		if heard++; heard == 2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || heard != 2 {
		t.Errorf("it heard %d times of it, and ended with %v", heard, err)
	}
}
