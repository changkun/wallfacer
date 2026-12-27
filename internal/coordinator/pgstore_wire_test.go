// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/speccomment"
)

// execModes are the two ways the pool sends a statement that differ in what
// the server sees: with the default, pgx asks for the parameter types first;
// with exec, each parameter is encoded from its Go type alone.
var execModes = []string{"cache_statement", "exec"}

var (
	at0 = time.Date(2026, 3, 1, 10, 0, 0, 123456000, time.UTC)
	at1 = at0.Add(time.Hour)
	at2 = at0.Add(2 * time.Hour)
)

const (
	wireOrg  = "org_1"
	wireRepo = "github.com/acme/widgets"
)

// fullThread sets every field, each to a value of its own, so two columns
// cannot change places unnoticed.
func fullThread(id string) speccomment.Thread {
	return speccomment.Thread{
		ID: id, OrgID: wireOrg, WorkspaceID: wireRepo, SpecPath: "specs/local/x.md",
		Anchor: speccomment.Anchor{
			SectionPath: []string{"Design", "Storage"}, LineHash: "hash", Prefix: "before", Suffix: "after",
			ExactText: `a "quoted" <line>`, LineHint: 12, CommitSHA: "c0", BlobSHA: "b0",
		},
		AuthorSub: "u_author", CreatedAt: at0,
		Resolved: true, ResolvedBy: "u_resolver", ResolvedAt: at2, Status: speccomment.StatusResolved, Key: "hash of a key",
		Comments: []speccomment.Comment{
			{ID: id + "-c1", ThreadID: id, AuthorSub: "u_author", Body: "root", CreatedAt: at0},
			{ID: id + "-c2", ThreadID: id, ParentID: id + "-c1", AuthorSub: "u_replier", Body: "reply", CreatedAt: at1, EditedAt: at2},
		},
	}
}

// inUTC rewrites the times of a thread read back, which arrive in the local
// zone, so threads compare by value.
func inUTC(t speccomment.Thread) speccomment.Thread {
	utc := func(v time.Time) time.Time {
		if v.IsZero() {
			return time.Time{}
		}
		return v.UTC()
	}
	t.CreatedAt, t.ResolvedAt = utc(t.CreatedAt), utc(t.ResolvedAt)
	t.Comments = append([]speccomment.Comment(nil), t.Comments...)
	for i := range t.Comments {
		t.Comments[i].CreatedAt, t.Comments[i].EditedAt = utc(t.Comments[i].CreatedAt), utc(t.Comments[i].EditedAt)
	}
	return t
}

func mustPut(t *testing.T, st CommentStore, threads ...speccomment.Thread) {
	t.Helper()
	for _, th := range threads {
		if err := st.PutThread(t.Context(), th); err != nil {
			t.Fatalf("PutThread %s: %v", th.ID, err)
		}
	}
}

func mustGet(t *testing.T, st CommentStore, org, id string) speccomment.Thread {
	t.Helper()
	got, ok, err := st.GetThread(t.Context(), org, id)
	if err != nil || !ok {
		t.Fatalf("GetThread(%s, %s) = found %v, %v; want the thread", org, id, ok, err)
	}
	return inUTC(got)
}

// TestCoordinator_PostgresRoundTrip holds that every field of a thread and of
// its comments comes back as it was stored.
func TestCoordinator_PostgresRoundTrip(t *testing.T) {
	for _, mode := range execModes {
		t.Run(mode, func(t *testing.T) {
			st := newFakePostgres(t).store(mode)
			want := fullThread("01A")
			mustPut(t, st, want)
			if got := mustGet(t, st, wireOrg, "01A"); !reflect.DeepEqual(got, want) {
				t.Errorf("thread = %+v\nwant     %+v", got, want)
			}
		})
	}
}

// TestCoordinator_PostgresUpdate holds what a second PutThread of the same
// thread changes: the anchor, the resolution and the text of a comment. Who
// opened the thread, where and when stays as first stored, and a comment that
// is left out is not deleted.
func TestCoordinator_PostgresUpdate(t *testing.T) {
	for _, mode := range execModes {
		t.Run(mode, func(t *testing.T) {
			st := newFakePostgres(t).store(mode)
			first := fullThread("01A")
			mustPut(t, st, first)

			next := fullThread("01A")
			next.SpecPath, next.AuthorSub, next.CreatedAt = "specs/other.md", "u_forged", at1
			next.Anchor.ExactText, next.Key = "moved", "hash of another key"
			next.Resolved, next.ResolvedBy, next.ResolvedAt, next.Status = false, "", time.Time{}, speccomment.StatusActive
			next.Comments = []speccomment.Comment{
				{ID: "01A-c1", ThreadID: "01A", ParentID: "x", AuthorSub: "u_forged", Body: "root, edited", CreatedAt: at2, EditedAt: at1},
				{ID: "01A-c3", ThreadID: "01A", ParentID: "01A-c1", AuthorSub: "u_third", Body: "late", CreatedAt: at2},
			}
			mustPut(t, st, next)

			want := fullThread("01A")
			want.Anchor.ExactText = "moved"
			want.Resolved, want.ResolvedBy, want.ResolvedAt, want.Status = false, "", time.Time{}, speccomment.StatusActive
			want.Comments[0].Body, want.Comments[0].EditedAt = "root, edited", at1
			want.Comments = append(want.Comments, next.Comments[1])
			if got := mustGet(t, st, wireOrg, "01A"); !reflect.DeepEqual(got, want) {
				t.Errorf("thread = %+v\nwant     %+v", got, want)
			}
		})
	}
}

// TestCoordinator_PostgresUnsetTimesAreNull holds that an open thread and an
// unedited comment store NULL and not the year 1.
func TestCoordinator_PostgresUnsetTimesAreNull(t *testing.T) {
	db := newFakePostgres(t)
	th := fullThread("01A")
	th.ResolvedAt = time.Time{}
	mustPut(t, db.store("exec"), th)

	if v, ok := db.row("spec_comment_threads", "01A")["resolved_at"]; !ok || v != nil {
		t.Errorf("resolved_at = %v, want NULL", v)
	}
	if v, ok := db.row("spec_comments", "01A-c1")["edited_at"]; !ok || v != nil {
		t.Errorf("edited_at = %v, want NULL", v)
	}
	if v, _ := db.row("spec_comments", "01A-c2")["edited_at"].(time.Time); !v.Equal(at2) {
		t.Errorf("edited_at of an edited comment = %v, want %v", v, at2)
	}
}

// TestCoordinator_PostgresScope holds the tenant boundary and the listing:
// one repository of one tenant, in id order, each comment under its thread.
func TestCoordinator_PostgresScope(t *testing.T) {
	for _, mode := range execModes {
		t.Run(mode, func(t *testing.T) {
			st := newFakePostgres(t).store(mode)
			a, b := fullThread("01A"), fullThread("01B")
			a.Comments[0].ID, a.Comments[1].ID = "c1", "c4"
			b.Comments[0].ID, b.Comments[1].ID = "c2", "c3"
			bare := fullThread("01C")
			bare.Comments = nil
			otherOrg, otherRepo := fullThread("01D"), fullThread("01E")
			otherOrg.OrgID, otherRepo.WorkspaceID = "org_2", "github.com/acme/gadgets"
			mustPut(t, st, bare, b, otherRepo, a, otherOrg)

			list, err := st.ThreadsForRepo(t.Context(), wireOrg, wireRepo)
			if err != nil {
				t.Fatalf("ThreadsForRepo: %v", err)
			}
			want := []speccomment.Thread{a, b, bare}
			if len(list) != len(want) {
				t.Fatalf("threads = %v, want 01A, 01B, 01C", ids(list))
			}
			for i := range want {
				if got := inUTC(list[i]); !reflect.DeepEqual(got, want[i]) {
					t.Errorf("thread %d = %+v\nwant       %+v", i, got, want[i])
				}
			}

			if list, err := st.ThreadsForRepo(t.Context(), wireOrg, "github.com/none"); err != nil || list != nil {
				t.Errorf("threads of a repository without any = %v, %v; want none", list, err)
			}
			for _, miss := range [][2]string{{wireOrg, "01D"}, {"org_2", "01A"}, {wireOrg, "nope"}} {
				got, ok, err := st.GetThread(t.Context(), miss[0], miss[1])
				if err != nil || ok || got.ID != "" {
					t.Errorf("GetThread(%s, %s) = %+v, %v, %v; want a miss", miss[0], miss[1], got, ok, err)
				}
			}
		})
	}
}

// TestCoordinator_PostgresReadFailures holds that a query which fails, before
// or after its first rows, is an error and never a short or empty result.
func TestCoordinator_PostgresReadFailures(t *testing.T) {
	db := newFakePostgres(t)
	mustPut(t, db.store("cache_statement"), fullThread("01A"))

	for _, tt := range []struct{ name, stage, match string }{
		{"threads refused", "prepare", "FROM spec_comment_threads"},
		{"threads cut off", "run", "FROM spec_comment_threads"},
		{"comments refused", "prepare", "FROM spec_comments "},
		{"comments cut off", "run", "FROM spec_comments "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// A pool of its own: a statement prepared before would not be prepared again.
			st := db.store("cache_statement")
			db.failWhen(tt.stage, tt.match)
			defer db.failWhen("", "")
			if list, err := st.ThreadsForRepo(t.Context(), wireOrg, wireRepo); err == nil || !strings.Contains(err.Error(), "injected") || list != nil {
				t.Errorf("ThreadsForRepo = %v, %v; want only the server's error", list, err)
			}
			if got, ok, err := st.GetThread(t.Context(), wireOrg, "01A"); err == nil || !strings.Contains(err.Error(), "injected") || ok || got.ID != "" {
				t.Errorf("GetThread = %+v, %v, %v; want only the server's error", got, ok, err)
			}
		})
	}
}

// TestCoordinator_PostgresUnreadableRows holds that a stored value the thread
// cannot carry is an error and not a thread with the field left empty.
func TestCoordinator_PostgresUnreadableRows(t *testing.T) {
	for _, tt := range []struct {
		name, table, id, column string
		value                   any
	}{
		{"anchor is not an object", "spec_comment_threads", "01A", "anchor", `"just text"`},
		{"thread column is NULL", "spec_comment_threads", "01A", "resolved_by", nil},
		{"comment column is NULL", "spec_comments", "01A-c2", "body", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := newFakePostgres(t)
			st := db.store("cache_statement")
			mustPut(t, st, fullThread("01A"))
			db.put(tt.table, tt.id, tt.column, tt.value)
			if list, err := st.ThreadsForRepo(t.Context(), wireOrg, wireRepo); err == nil {
				t.Errorf("ThreadsForRepo = %+v, want an error", list)
			}
			if got, ok, err := st.GetThread(t.Context(), wireOrg, "01A"); err == nil || ok {
				t.Errorf("GetThread = %+v, %v, %v; want an error", got, ok, err)
			}
		})
	}
}

// TestCoordinator_PostgresPutIsAllOrNothing holds that a write which fails at
// any step leaves the thread as it was, comments included.
func TestCoordinator_PostgresPutIsAllOrNothing(t *testing.T) {
	for _, tt := range []struct{ name, stage, match string }{
		{"begin", "run", "begin"},
		{"the thread", "run", "INSERT INTO spec_comment_threads"},
		{"a comment", "run", "INSERT INTO spec_comments "},
		{"commit", "run", "commit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := newFakePostgres(t)
			st := db.store("cache_statement")
			want := fullThread("01A")
			mustPut(t, st, want)

			changed := fullThread("01A")
			changed.Status = speccomment.StatusOutdated
			changed.Comments[0].Body = "changed"
			db.failWhen(tt.stage, tt.match)
			err := st.PutThread(t.Context(), changed)
			db.failWhen("", "")
			if err == nil || !strings.Contains(err.Error(), "injected") {
				t.Fatalf("PutThread = %v, want the server's error", err)
			}
			if got := mustGet(t, st, wireOrg, "01A"); !reflect.DeepEqual(got, want) {
				t.Errorf("thread after a failed write = %+v\nwant                           %+v", got, want)
			}
		})
	}
}

// TestCoordinator_PostgresCommentNeedsItsThread holds that a comment is stored
// under the thread it was put with, whatever thread id it carries.
func TestCoordinator_PostgresCommentNeedsItsThread(t *testing.T) {
	st := newFakePostgres(t).store("exec")
	th := fullThread("01A")
	th.Comments[0].ThreadID = "01Z"
	mustPut(t, st, th)
	if got := mustGet(t, st, wireOrg, "01A"); len(got.Comments) != 2 || got.Comments[0].ThreadID != "01A" {
		t.Errorf("comments = %+v, want both under 01A", got.Comments)
	}
}
