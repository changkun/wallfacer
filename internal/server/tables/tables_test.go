// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package tables_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

type person struct {
	ID      string    `db:"id"`
	Name    string    `db:"name"`
	Email   string    `db:"email"`
	Picture string    `db:"picture"`
	Org     string    `db:"org"`
	Created time.Time `db:"created"`
}

type session struct {
	ID     string    `db:"id"`
	Person string    `db:"person"`
	Ends   time.Time `db:"ends"`
}

// A thing is of a table with news. The migrations of this repository are not about it, so
// the tests make the table.
type thing struct {
	ID       string    `db:"id"`
	Of       string    `db:"place"`
	Tags     []string  `db:"tags"`
	Revision int64     `db:"revision"`
	Leaves   time.Time `db:"leaves"`
}

const createThings = `CREATE TABLE things (id text PRIMARY KEY, place text NOT NULL, tags text[] NOT NULL, revision bigint NOT NULL, leaves timestamptz NOT NULL)`

var (
	things   = tables.Table[thing]{Name: "things"}
	people   = tables.Table[person]{Name: "people"}
	sessions = tables.Table[session]{Name: "sessions"}
	missing  = tables.Table[session]{Name: "there_is_none"}
)

// each runs a test against both stores: they are one store to a caller.
func each(t *testing.T, test func(t *testing.T, s tables.Store)) {
	t.Run("memory", func(t *testing.T) { test(t, tables.NewMemory()) })
	t.Run("postgres", func(t *testing.T) {
		address := postgrestest.URL(t)
		db, err := postgres.New(t.Context(), postgrestest.Pooled(t, address), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		if _, err := db.Pool().Exec(t.Context(), createThings); err != nil {
			t.Fatal(err)
		}
		test(t, pgtables.New(db.Pool()))
	})
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRowsAreKeptAndFound(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	each(t, func(t *testing.T, s tables.Store) {
		ctx := t.Context()
		ok(t, s.Change(ctx, func(x tables.Rows) error {
			return errors.Join(
				people.Put(ctx, x, person{ID: "1", Name: "Ada", Created: now}),
				people.Put(ctx, x, person{ID: "2", Name: "Bob", Created: now}),
				people.Put(ctx, x, person{ID: "2", Name: "Ada", Email: "bob@example.com", Created: now}),
				sessions.Put(ctx, x, session{ID: "a", Person: "1", Ends: now}),
				sessions.Put(ctx, x, session{ID: "b", Person: "1", Ends: now.Add(time.Minute)}),
				sessions.Put(ctx, x, session{ID: "c", Person: "2", Ends: now.Add(time.Minute)}),
			)
		}))
		ok(t, s.Change(ctx, func(x tables.Rows) error {
			return errors.Join(sessions.RemoveOld(ctx, x, now), sessions.Remove(ctx, x, "person", "2"))
		}))
		ok(t, s.View(ctx, func(x tables.Rows) error {
			named, err := people.Find(ctx, x, "name", "Ada")
			if err != nil || len(named) != 2 {
				t.Errorf("found = %v, %v", named, err)
			}
			second, err := people.One(ctx, x, "id", "2")
			if want := (person{ID: "2", Name: "Ada", Email: "bob@example.com", Created: second.Created}); err != nil || second != want || !second.Created.Equal(now) {
				t.Errorf("the row that took the place of another = %+v, %v", second, err)
			}
			if _, err := people.One(ctx, x, "id", "3"); !errors.Is(err, tables.ErrNotFound) {
				t.Errorf("a row that is not there: %v", err)
			}
			if n, err := sessions.Count(ctx, x); err != nil || n != 1 {
				t.Errorf("%d sessions are left, %v", n, err)
			}
			return nil
		}))
	})
}

// Some rows have a column that is large, and most who ask for them do not need it.
func TestSomeColumnsOfATable(t *testing.T) {
	type name struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	names := tables.Table[name]{Name: people.Name}
	each(t, func(t *testing.T, s tables.Store) {
		ctx := t.Context()
		ok(t, s.Change(ctx, func(x tables.Rows) error {
			return people.Put(ctx, x, person{ID: "1", Name: "Ada", Org: "Acme", Email: "ada@example.com"})
		}))
		ok(t, s.View(ctx, func(x tables.Rows) error {
			found, err := names.Find(ctx, x, "org", "Acme")
			if err != nil || !slices.Equal(found, []name{{ID: "1", Name: "Ada"}}) {
				t.Errorf("found = %+v, %v", found, err)
			}
			return nil
		}))
	})
}

func TestNews(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	each(t, func(t *testing.T, s tables.Store) {
		ctx := t.Context()
		ok(t, s.Change(ctx, func(x tables.Rows) error {
			return errors.Join(
				things.Put(ctx, x, thing{ID: "before", Of: "here", Tags: []string{}, Revision: 2, Leaves: now.Add(time.Hour)}),
				things.Put(ctx, x, thing{ID: "after", Of: "here", Tags: []string{"a", "b"}, Revision: 3, Leaves: now.Add(time.Microsecond)}),
				things.Put(ctx, x, thing{ID: "left", Of: "here", Tags: []string{}, Revision: 4, Leaves: now}),
				things.Put(ctx, x, thing{ID: "elsewhere", Of: "there", Tags: []string{}, Revision: 5, Leaves: now.Add(time.Hour)}),
			)
		}))
		ok(t, s.View(ctx, func(x tables.Rows) error {
			news, err := things.News(ctx, x, "place", "here", 2, now)
			if err != nil || len(news) != 1 || news[0].ID != "after" || !slices.Equal(news[0].Tags, []string{"a", "b"}) {
				t.Errorf("news = %+v, %v", news, err)
			}
			return nil
		}))
	})
}

// Of two changes that meet, the second one sees what the first one did.
func TestChangesComeOneAfterTheOther(t *testing.T) {
	each(t, func(t *testing.T, s tables.Store) {
		ctx := t.Context()
		ok(t, s.Change(ctx, func(x tables.Rows) error { return people.Put(ctx, x, person{ID: "1", Created: time.Now()}) }))
		var all sync.WaitGroup
		for range 5 {
			all.Go(func() {
				if err := s.Change(ctx, func(x tables.Rows) error {
					p, err := people.One(ctx, x, "id", "1")
					if err != nil {
						return err
					}
					p.Name += "x"
					return people.Put(ctx, x, p)
				}); err != nil {
					t.Error(err)
				}
			})
		}
		all.Wait()
		ok(t, s.View(ctx, func(x tables.Rows) error {
			if p, err := people.One(ctx, x, "id", "1"); err != nil || p.Name != "xxxxx" {
				t.Errorf("after five changes: %q, %v", p.Name, err)
			}
			return nil
		}))
	})
}

func TestAChangeThatFailsDidNotHappen(t *testing.T) {
	each(t, func(t *testing.T, s tables.Store) {
		ctx, wrong := t.Context(), errors.New("wrong")
		if err := s.Change(ctx, func(x tables.Rows) error {
			return errors.Join(people.Put(ctx, x, person{ID: "1", Created: time.Now()}), wrong)
		}); !errors.Is(err, wrong) {
			t.Fatalf("err = %v", err)
		}
		ok(t, s.View(ctx, func(x tables.Rows) error {
			if n, err := people.Count(ctx, x); err != nil || n != 0 {
				t.Errorf("%d rows are there, %v", n, err)
			}
			return nil
		}))
	})
}

// What the database refuses is told, with the table that it was about.
func TestTheDatabaseRefuses(t *testing.T) {
	address := postgrestest.URL(t)
	db, err := postgres.New(t.Context(), address, address)
	ok(t, err)
	t.Cleanup(db.Close)
	s := pgtables.New(db.Pool())
	for name, do := range map[string]func(ctx context.Context, x tables.Rows) error{
		"find":      func(ctx context.Context, x tables.Rows) error { _, err := missing.Find(ctx, x, "id", "1"); return err },
		"put":       func(ctx context.Context, x tables.Rows) error { return missing.Put(ctx, x, session{}) },
		"remove":    func(ctx context.Context, x tables.Rows) error { return missing.Remove(ctx, x, "id", "1") },
		"removeOld": func(ctx context.Context, x tables.Rows) error { return missing.RemoveOld(ctx, x, time.Now()) },
		"news": func(ctx context.Context, x tables.Rows) error {
			_, err := things.News(ctx, x, "place", "here", 0, time.Now())
			return err
		},
		"count": func(ctx context.Context, x tables.Rows) error { _, err := missing.Count(ctx, x); return err },
	} {
		if err := s.Change(t.Context(), func(x tables.Rows) error { return do(t.Context(), x) }); err == nil {
			t.Errorf("%s: a table that does not exist was used", name)
		}
	}
}
