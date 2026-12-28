// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// storeFactory builds a fresh CommentStore for one subtest run.
type storeFactory struct {
	name string
	make func(t *testing.T) CommentStore
}

// commentStores returns the stores under contract test: memStore, the Postgres store with the
// fake server, and the same with a real one when there is one to test with.
func commentStores(_ *testing.T) []storeFactory {
	out := []storeFactory{{
		name: "mem",
		make: func(*testing.T) CommentStore { return NewMemCommentStore() },
	}}
	for _, mode := range execModes {
		out = append(out, storeFactory{
			name: "fake postgres, " + mode,
			make: func(t *testing.T) CommentStore { return newFakePostgres(t).store(mode) },
		})
	}
	if postgrestest.Available() {
		out = append(out, storeFactory{
			name: "postgres",
			make: func(t *testing.T) CommentStore {
				dsn := postgrestest.URL(t)
				// The shared store owns the pool and runs the migrations; the
				// comment store borrows the pool.
				st, err := postgres.New(context.Background(), dsn, dsn)
				if err != nil {
					t.Fatalf("open pg store: %v", err)
				}
				t.Cleanup(st.Close)
				return NewPostgresCommentStore(st.Pool())
			},
		})
	}
	return out
}

func sampleThread(id, org, repo string) speccomment.Thread {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return speccomment.Thread{
		ID: id, OrgID: org, WorkspaceID: repo, SpecPath: "x.md",
		Anchor:    speccomment.Anchor{LineHash: "h", ExactText: "a line", SectionPath: []string{"S"}},
		AuthorSub: "u1", CreatedAt: now, Status: speccomment.StatusActive,
		Comments: []speccomment.Comment{{ID: id + "c1", ThreadID: id, AuthorSub: "u1", Body: "hi", CreatedAt: now}},
	}
}

func TestCommentStoreContract(t *testing.T) {
	const org, repo = "org_1", "github.com/acme/widgets"
	ctx := context.Background()

	for _, sf := range commentStores(t) {
		t.Run(sf.name, func(t *testing.T) {
			st := sf.make(t)

			// Put + Get round trips with comments intact.
			if err := st.PutThread(ctx, sampleThread("01A", org, repo)); err != nil {
				t.Fatalf("put: %v", err)
			}
			got, ok, err := st.GetThread(ctx, org, "01A")
			if err != nil || !ok {
				t.Fatalf("get: ok=%v err=%v", ok, err)
			}
			if len(got.Comments) != 1 || got.Comments[0].Body != "hi" {
				t.Fatalf("comments not round-tripped: %+v", got.Comments)
			}
			if got.Status != speccomment.StatusActive {
				t.Fatalf("status = %q, want active", got.Status)
			}

			// Update (resolve) replaces, not duplicates.
			upd := got
			upd.Resolved = true
			upd.ResolvedBy = "u2"
			upd.ResolvedAt = time.Now().UTC().Truncate(time.Millisecond)
			upd.Status = speccomment.StatusResolved
			if err := st.PutThread(ctx, upd); err != nil {
				t.Fatalf("update: %v", err)
			}
			got2, _, _ := st.GetThread(ctx, org, "01A")
			if !got2.Resolved || got2.ResolvedBy != "u2" || got2.Status != speccomment.StatusResolved {
				t.Fatalf("update not persisted: %+v", got2)
			}

			// ThreadsForRepo lists by org+repo; another org never appears.
			if err := st.PutThread(ctx, sampleThread("01B", org, repo)); err != nil {
				t.Fatalf("put 2: %v", err)
			}
			if err := st.PutThread(ctx, sampleThread("01C", "org_other", repo)); err != nil {
				t.Fatalf("put cross-org: %v", err)
			}
			list, err := st.ThreadsForRepo(ctx, org, repo)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			if len(list) != 2 || list[0].ID != "01A" || list[1].ID != "01B" {
				t.Fatalf("list = %v, want [01A 01B] sorted, org-scoped", ids(list))
			}

			// Cross-tenant get is a miss even with the right id.
			if _, ok, _ := st.GetThread(ctx, "org_other", "01A"); ok {
				t.Fatal("cross-tenant GetThread returned a thread")
			}
		})
	}
}

// A thread gets a key once, by its author, and nothing that is written to it takes the key
// away or gives it another one.
func TestCommentStoreContract_Bind(t *testing.T) {
	const org, repo, other = "org_1", "github.com/acme/widgets", "github.com/acme/gadgets"
	for _, sf := range commentStores(t) {
		t.Run(sf.name, func(t *testing.T) {
			st := sf.make(t)
			put := func(id, org, repo, author, key string) speccomment.Thread {
				t.Helper()
				th := sampleThread(id, org, repo)
				th.AuthorSub, th.Key = author, key
				mustPut(t, st, th)
				return th
			}
			before := put("01A", org, repo, "u1", "")
			put("01B", org, repo, "u1", "first")
			put("01C", org, repo, "u2", "")
			put("01D", org, other, "u1", "")
			put("01E", "org_2", repo, "u1", "")
			if err := st.Bind(t.Context(), org, repo, "u1", "second"); err != nil {
				t.Fatal(err)
			}
			before.Status = speccomment.StatusResolved
			mustPut(t, st, before) // as it was read before it was bound
			for _, want := range []struct{ id, org, key string }{
				{"01A", org, "second"}, {"01B", org, "first"}, {"01C", org, ""}, {"01D", org, ""}, {"01E", "org_2", ""},
			} {
				if got := mustGet(t, st, want.org, want.id); got.Key != want.key {
					t.Errorf("%s has the key %q, want %q", want.id, got.Key, want.key)
				}
			}
			if got := mustGet(t, st, org, "01A"); got.Status != speccomment.StatusResolved {
				t.Errorf("the thread is %q, want what was written last", got.Status)
			}
		})
	}
}

// Whatever a thread and its comments say comes back as it was stored. The fields are found by
// reflection, so one that is added later and that a store does not keep fails here.
func TestCommentStoreContract_KeepsEveryField(t *testing.T) {
	for _, sf := range commentStores(t) {
		t.Run(sf.name, func(t *testing.T) {
			st := sf.make(t)
			var want speccomment.Thread
			fill(t, reflect.ValueOf(&want).Elem(), new(int))
			for i := range want.Comments {
				want.Comments[i].ThreadID = want.ID // a store puts a comment under the thread that it came with
			}
			mustPut(t, st, want)
			if got := mustGet(t, st, want.OrgID, want.ID); !reflect.DeepEqual(got, want) {
				t.Errorf("one thread is\n%+v, want\n%+v", got, want)
			}
			all, err := st.ThreadsForRepo(t.Context(), want.OrgID, want.WorkspaceID)
			if err != nil || len(all) != 1 || !reflect.DeepEqual(inUTC(all[0]), want) {
				t.Errorf("the threads are\n%+v (%v), want\n%+v", all, err, want)
			}
		})
	}
}

// fill sets everything in v, each text, number and time to one that nothing else has.
func fill(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	*n++
	switch {
	case v.Type() == reflect.TypeFor[time.Time]():
		v.Set(reflect.ValueOf(time.Date(2026, 3, 1, 10, 0, *n, 123456000, time.UTC)))
	case v.Kind() == reflect.String:
		v.SetString(fmt.Sprintf("text %03d", *n))
	case v.Kind() == reflect.Bool:
		v.SetBool(true)
	case v.CanInt():
		v.SetInt(int64(*n))
	case v.Kind() == reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := range v.Len() {
			fill(t, v.Index(i), n)
		}
	case v.Kind() == reflect.Struct:
		for _, field := range v.Fields() {
			fill(t, field, n)
		}
	default:
		t.Fatalf("nothing is known to fill a %s with", v.Type())
	}
}

func ids(ts []speccomment.Thread) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}
