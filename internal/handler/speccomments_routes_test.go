// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const commentRepo = "github.com/acme/widgets"

// commentFixture is a handler whose workspace has a git remote and whose relay
// keeps what the browser submits.
type commentFixture struct {
	h     *Board
	ws    string
	relay *CommentRelay
	sent  []speccomment.Event
}

// commentHost is a host with a comment server and nothing else.
type commentHost struct{ noHost }

func (commentHost) HasCommentServer() bool { return true }

func newCommentFixture(t *testing.T) *commentFixture {
	t.Helper()
	f := &commentFixture{ws: t.TempDir(), relay: NewCommentRelay()}
	runGit(t, f.ws, "init")
	runGit(t, f.ws, "remote", "add", "origin", "https://"+commentRepo+".git")
	f.relay.SetSendUp(func(ev speccomment.Event) error {
		f.sent = append(f.sent, ev)
		return nil
	})
	// The second folder has neither the specs nor a remote.
	f.h = newHandler(t, store.None(), &runnertest.MockRunner{}, t.TempDir(), []string{t.TempDir(), f.ws}, nil)
	f.h.SetHost(commentHost{})
	f.h.SetCommentRelay(f.relay)
	return f
}

func (f *commentFixture) submit(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callRoute(t, f.h.SubmitSpecComment, http.MethodPost, "/api/spec-comments", body)
}

// receive lets the coordinator deliver a thread about a spec that no longer
// exists.
func (f *commentFixture) receive(id string) {
	f.relay.HandleInbound(frame(speccomment.Event{
		Op: speccomment.OpSync, Repo: commentRepo,
		Threads: []speccomment.Thread{{ID: id, SpecPath: "specs/deleted.md", Status: speccomment.StatusActive}},
	}))
}

// listedThread is one thread of the list response.
type listedThread struct {
	ID       string `json:"id"`
	Line     int    `json:"line"`
	Orphaned bool   `json:"orphaned"`
	Outdated bool   `json:"outdated"`
}

func (f *commentFixture) list(t *testing.T) map[string]listedThread {
	t.Helper()
	rec := callRoute(t, f.h.ListSpecComments, http.MethodGet, "/api/spec-comments", "")
	wantResponse(t, rec, http.StatusOK, "threads")
	out := map[string]listedThread{}
	for _, th := range decodeResponse[struct {
		Threads []listedThread `json:"threads"`
	}](t, rec).Threads {
		out[th.ID] = th
	}
	return out
}

// TestCommentRoute_ThreadFollowsItsLine creates a comment and lists it while
// the spec changes: it moves with its line, is marked outdated once the file
// differs, and is orphaned when the line or the file is gone.
func TestCommentRoute_ThreadFollowsItsLine(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newCommentFixture(t)
	writeTestSpec(t, f.ws, path, "First paragraph here.\n\nThe cache expires after an hour.\n\nLast paragraph here.\n")
	wantResponse(t, f.submit(t, `{"op":"create","spec":"`+path+`","body":"Why an hour?","start_line":3,"end_line":3}`), http.StatusAccepted, "")
	if len(f.sent) != 1 || f.sent[0].Repo != commentRepo || f.sent[0].Thread == nil || f.sent[0].Thread.Comments[0].Body != "Why an hour?" {
		t.Fatalf("sent %+v, want one new thread for %s", f.sent, commentRepo)
	}
	created := *f.sent[0].Thread
	created.ID, created.Status = "t1", speccomment.StatusActive
	closed := created
	closed.ID, closed.Status = "t2", speccomment.StatusOutdated
	f.relay.HandleInbound(frame(speccomment.Event{
		Op: speccomment.OpSync, Repo: commentRepo, Threads: []speccomment.Thread{created, closed},
	}))

	steps := []struct {
		name, content string
		want          listedThread
	}{
		{"unchanged", "", listedThread{ID: "t1", Line: 3}},
		{"a line is added above", "New opening.\n\nFirst paragraph here.\n\nThe cache expires after an hour.\n\nLast paragraph here.\n", listedThread{ID: "t1", Line: 5, Outdated: true}},
		{"the line is gone", "Something else entirely.\n", listedThread{ID: "t1", Orphaned: true}},
		{"the spec does not parse", unparseableSpec, listedThread{ID: "t1", Orphaned: true}},
	}
	for _, step := range steps {
		if step.content != "" {
			writeTestSpec(t, f.ws, path, step.content)
		}
		got := f.list(t)
		if got["t1"] != step.want {
			t.Errorf("%s: thread = %+v, want %+v", step.name, got["t1"], step.want)
		}
		if got["t2"] != (listedThread{ID: "t2"}) {
			t.Errorf("%s: closed thread = %+v, want it without a line", step.name, got["t2"])
		}
	}
	if err := os.Remove(filepath.Join(f.ws, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
	if got := f.list(t)["t1"]; !got.Orphaned {
		t.Errorf("the spec is deleted: thread = %+v, want it orphaned", got)
	}
}

// TestCommentRoute_ReplyNamesItsThread forwards a reply with the thread and the
// comment it answers.
func TestCommentRoute_ReplyNamesItsThread(t *testing.T) {
	t.Parallel()
	f := newCommentFixture(t)
	f.receive("t1")
	wantResponse(t, f.submit(t, `{"op":"reply","spec":"specs/a.md","thread_id":"t1","parent_id":"c1","body":"Agreed."}`), http.StatusAccepted, "")
	if len(f.sent) != 1 || f.sent[0].Comment == nil {
		t.Fatalf("sent %+v, want one reply", f.sent)
	}
	if c := f.sent[0].Comment; c.ThreadID != "t1" || c.ParentID != "c1" || c.Body != "Agreed." {
		t.Errorf("reply = %+v, want it to name t1 and c1", c)
	}
}

// TestCommentRoute_ThreadOfADeletedSpec closes and reopens a thread whose spec
// is gone.
func TestCommentRoute_ThreadOfADeletedSpec(t *testing.T) {
	t.Parallel()
	f := newCommentFixture(t)
	f.receive("t1")
	for i, op := range []string{speccomment.OpResolve, speccomment.OpReopen, speccomment.OpOutdated} {
		wantResponse(t, f.submit(t, `{"op":"`+op+`","spec":"specs/deleted.md","thread_id":"t1"}`), http.StatusAccepted, "")
		if len(f.sent) != i+1 || f.sent[i].Op != op || f.sent[i].Repo != commentRepo || f.sent[i].Thread.ID != "t1" {
			t.Errorf("sent %+v, want %s of t1", f.sent, op)
		}
	}
}

// TestCommentRoute_RefusedSubmissions lists what is not forwarded, and the
// answers when the coordinator does not take an operation.
func TestCommentRoute_RefusedSubmissions(t *testing.T) {
	t.Parallel()
	f := newCommentFixture(t)
	writeTestSpec(t, f.ws, "specs/a.md", "# A\n")
	writeTestSpec(t, f.ws, "specs/broken.md", unparseableSpec)
	for _, tc := range []struct {
		name, body string
		code       int
		text       string
	}{
		{"broken JSON", "{", http.StatusBadRequest, "invalid_body"},
		{"no spec", `{"op":"create"}`, http.StatusBadRequest, "spec_path_missing"},
		{"unknown spec", `{"op":"create","spec":"specs/none.md"}`, http.StatusNotFound, "spec_not_found"},
		{"spec that does not parse", `{"op":"create","spec":"specs/broken.md"}`, http.StatusUnprocessableEntity, "spec_unreadable"},
		{"unknown thread", `{"op":"resolve","spec":"specs/a.md","thread_id":"t7"}`, http.StatusNotFound, "spec_comment_not_found"},
		{"unknown operation", `{"op":"delete","spec":"specs/a.md"}`, http.StatusBadRequest, "spec_comment_action_unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) { wantResponse(t, f.submit(t, tc.body), tc.code, tc.text) })
	}
	if len(f.sent) != 0 {
		t.Errorf("forwarded %+v, want nothing", f.sent)
	}

	f.receive("t1")
	resolve := `{"op":"resolve","spec":"specs/a.md","thread_id":"t1"}`
	f.relay.SetSendUp(func(speccomment.Event) error { return errors.New("socket closed") })
	wantResponse(t, f.submit(t, resolve), http.StatusBadGateway, "spec_comment_not_sent")
	f.relay.SetSendUp(nil)
	wantResponse(t, f.submit(t, resolve), http.StatusServiceUnavailable, "spec_comments_unavailable")
	f.h.SetHost(noHost{})
	wantResponse(t, f.submit(t, resolve), http.StatusServiceUnavailable, "spec_comments_no_server")
}

// TestCommentRoute_StreamSendsEvents delivers an inbound event to a browser
// that listens, and ends when the browser is gone.
func TestCommentRoute_StreamSendsEvents(t *testing.T) {
	t.Parallel()
	f := newCommentFixture(t)
	event := frame(speccomment.Event{
		Op: speccomment.OpCreate, Repo: commentRepo, Thread: &speccomment.Thread{ID: "t9", Status: speccomment.StatusActive},
	})

	rec := newSyncSSERecorder()
	done, cancel := startStream(t, f.h.StreamSpecComments, rec, "/api/spec-comments/stream")
	waittest.For(t, testwait.Limit, func() bool {
		f.relay.HandleInbound(event) // the stream may not listen yet
		return strings.Contains(rec.body(), "event: spec-comment") && strings.Contains(rec.body(), `"t9"`)
	})
	cancel()
	waitClosed(t, done)

	gone, _ := startStream(t, f.h.StreamSpecComments, newDroppedClient(""), "/api/spec-comments/stream")
	waittest.For(t, testwait.Limit, func() bool {
		f.relay.HandleInbound(event)
		select {
		case <-gone:
			return true
		default:
			return false
		}
	})

	w := newNonFlushingWriter()
	f.h.StreamSpecComments(w, httptest.NewRequest(http.MethodGet, "/api/spec-comments/stream", nil))
	if w.code != http.StatusInternalServerError {
		t.Errorf("status without streaming = %d, want 500", w.code)
	}
}

// TestCommentRoute_RelayInput keeps a thread that names no workspace under the
// repository of its event, ignores frames it cannot use, and never waits for a
// browser that does not read.
func TestCommentRoute_RelayInput(t *testing.T) {
	t.Parallel()
	relay := NewCommentRelay()
	id, ch := relay.Subscribe()
	defer relay.Unsubscribe(id)

	for _, data := range []string{"{", `{"type":"presence"}`, `{"type":"spec-comment","threads":7}`} {
		relay.HandleInbound([]byte(data))
	}
	relay.HandleInbound(frame(speccomment.Event{Op: speccomment.OpReply, Repo: commentRepo}))
	if got := relay.ThreadsForRepo(commentRepo); len(got) != 0 {
		t.Errorf("threads = %+v, want none", got)
	}
	if n := len(ch); n != 1 {
		t.Errorf("listener got %d events, want only the usable one", n)
	}

	for range 2 * cap(ch) {
		relay.HandleInbound(frame(speccomment.Event{Op: speccomment.OpCreate, Repo: commentRepo, Thread: &speccomment.Thread{ID: "t1"}}))
	}
	if got := relay.ThreadsForRepo(commentRepo); len(got) != 1 || got[0].ID != "t1" {
		t.Errorf("threads = %+v, want t1", got)
	}
	if len(ch) != cap(ch) {
		t.Errorf("listener holds %d events, want a full buffer of %d", len(ch), cap(ch))
	}
}

// TestCommentRoute_WithoutCoordination answers every request when the server
// has no connection to a coordinator.
func TestCommentRoute_WithoutCoordination(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	wantResponse(t, callRoute(t, h.ListSpecComments, http.MethodGet, "/api/spec-comments", ""), http.StatusOK, `"threads":[]`)
	wantResponse(t, callRoute(t, h.SubmitSpecComment, http.MethodPost, "/api/spec-comments", "{}"), http.StatusServiceUnavailable, "spec_comments_unavailable")
	wantResponse(t, callRoute(t, h.StreamSpecComments, http.MethodGet, "/api/spec-comments/stream", ""), http.StatusServiceUnavailable, "spec_comments_unavailable")
}

// The names of the server come with the comments, and those of a login are gone with it.
func TestCommentRoute_NamesTheAuthors(t *testing.T) {
	t.Parallel()
	f := newCommentFixture(t)
	names := func() map[string]speccomment.Person {
		rec := callRoute(t, f.h.ListSpecComments, http.MethodGet, "/api/spec-comments", "")
		return decodeResponse[struct {
			People map[string]speccomment.Person `json:"people"`
		}](t, rec).People
	}
	thread := speccomment.Thread{ID: "t", WorkspaceID: commentRepo, SpecPath: "specs/a.md", AuthorSub: "p-1", Comments: []speccomment.Comment{{AuthorSub: "p-1"}}}
	f.relay.HandleInbound(frame(speccomment.Event{
		Op: speccomment.OpSync, Repo: commentRepo, Threads: []speccomment.Thread{thread},
		People: map[string]speccomment.Person{"p-1": {Name: "Bo"}, "p-3": {Name: "Not here"}},
	}))
	if got := names(); len(got) != 1 || got["p-1"].Name != "Bo" {
		t.Errorf("people = %+v, want only the author", got)
	}
	thread.Comments = append(thread.Comments, speccomment.Comment{AuthorSub: "p-2"})
	f.relay.HandleInbound(frame(speccomment.Event{
		Op: speccomment.OpReply, Repo: commentRepo, Thread: &thread,
		People: map[string]speccomment.Person{"p-1": {Name: "Bo Li"}, "p-2": {Name: "Cy", Picture: "https://example.com/cy.png"}},
	}))
	if got := names(); len(got) != 2 || got["p-1"].Name != "Bo Li" || got["p-2"].Picture != "https://example.com/cy.png" {
		t.Errorf("people = %+v after an answer, want both with their newest names", got)
	}

	f.relay.Forget()
	f.relay.HandleInbound(frame(speccomment.Event{Op: speccomment.OpSync, Repo: commentRepo, Threads: []speccomment.Thread{thread}}))
	if got := names(); len(got) != 0 {
		t.Errorf("people = %+v, want nobody: they came with another login", got)
	}
}
