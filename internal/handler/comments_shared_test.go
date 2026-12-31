// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

const commentRepo = "github.com/acme/widgets"

// commentServer is the server of a team, with what is needed to comment there.
type commentServer struct {
	*testing.T
	url   string
	reg   *coordinator.Registry
	store coordinator.CommentStore
}

func newCommentServer(t *testing.T) *commentServer {
	t.Helper()
	s := &commentServer{T: t, reg: coordinator.NewRegistry(), store: coordinator.NewMemCommentStore()}
	service := coordinator.NewCommentService(s.store, s.reg)
	service.People = func(_ context.Context, ids []string) (map[string]speccomment.Person, error) {
		named := map[string]speccomment.Person{}
		for _, id := range ids {
			named[id] = speccomment.Person{Name: strings.ToUpper(id[:1]) + id[1:]}
		}
		return named, nil
	}
	c := coordinator.NewCoordinator(s.reg)
	c.SetCommentService(service)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		c.HandleWS(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: sub, OrgID: "acme"})))
	}))
	t.Cleanup(srv.Close)
	s.url = "ws" + strings.TrimPrefix(srv.URL, "http")
	return s
}

// theTeam is that of a computer whose workspaces all belong to one organization.
type theTeam struct{ *core.Team }

func (t theTeam) Of(string) *core.Team { return t.Team }
func (t theTeam) Joined() []*core.Team { return []*core.Team{t.Team} }
func (t theTeam) Has(string) bool      { return true }

// joinsAs has a computer share comments with a team as one of its members.
func joinsAs(h *Handler, id string) *core.Team {
	t := &core.Team{
		Member: id, Comments: h.NewCommentRelay(),
		SharesComments: func() bool { return true }, CannotRead: func(string) bool { return false },
	}
	h.SetTeams(theTeam{t})
	return t
}

// relay is what has the comments of the team at a computer.
func (c *waitingChats) relay() *core.CommentRelay { return c.team.Comments }

// computer connects the computer of a member, with their copy of a spec. It stays connected
// until the test ends, also when wallfacer starts again there.
func (s *commentServer) computer(id, spec string) *waitingChats {
	s.Helper()
	c := newWaitingChatsOf(s.T, s.connects(id))
	runGit(s.T, c.folder, "init", "-q")
	runGit(s.T, c.folder, "remote", "add", "origin", "https://"+commentRepo+".git")
	spectest.Write(s.T, c.folder, "specs/cache.md", spec)
	c.start()
	s.wait(func() bool {
		return slices.ContainsFunc(s.reg.InstancesForRemote(commentRepo), func(i coordinator.Instance) bool { return i.Principal.Sub == id })
	})
	return c
}

func (s *commentServer) connects(id string) func(*Handler) *core.Team {
	return func(h *Handler) *core.Team {
		team := joinsAs(h, id)
		relay := team.Comments
		conn := client.NewConnector(client.Config{
			Access:    func() (client.Access, bool) { return client.Access{URL: s.url, Token: id}, true },
			OptedIn:   func() bool { return true },
			OnInbound: relay.HandleInbound,
			Manifest: func() coordinator.Manifest {
				return coordinator.NewManifest("computer-of-"+id, "dev", []coordinator.WorkspaceRef{{Remote: commentRepo, Readable: true}}, []string{"comments"})
			},
		})
		relay.SetSendUp(func(ev speccomment.Event) error { return conn.Send(ev) })
		ctx, stop := context.WithCancel(s.Context())
		var runs sync.WaitGroup
		runs.Go(func() { conn.Run(ctx) })
		s.Cleanup(func() { stop(); runs.Wait() })
		return team
	}
}

func (s *commentServer) wait(until func() bool) {
	s.Helper()
	testwait.For(s.T, until)
}

// becomes waits until a comment of a computer is as it is meant to be, and returns it.
func (c *waitingChats) becomes(id string, as func(core.CommentThread) bool) core.CommentThread {
	c.t.Helper()
	var got core.CommentThread
	testwait.For(c.t, func() bool {
		threads := c.threads(c.h.ListComments, http.MethodGet, nil)
		i := slices.IndexFunc(threads, func(t core.CommentThread) bool { return t.ID == id })
		if i < 0 {
			return false
		}
		got = threads[i]
		return as(got)
	})
	return got
}

func in(state comments.State) func(core.CommentThread) bool {
	return func(t core.CommentThread) bool { return t.State == state }
}

const (
	kims = "---\ntitle: Cache\n---\n\n# Cache\n\nKeep it small.\n"
	adas = "---\ntitle: Cache\nstatus: drafted\nauthor: Ada\n---\n\n# Cache\n\nA note.\n\nKeep it small.\n"
)

func small(line int) map[string]any {
	return map[string]any{"path": "specs/cache.md", "from": line, "to": line, "lines": "Keep it small.", "text": " How small? \n"}
}

// Two people see the comments of each other, each at the lines of their own copy. The agent of
// one of them answers for both.
func TestTeamComments_AnAgentAnswers(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim, ada := s.computer("kim", kims), s.computer("ada", adas)

	made := kim.threads(kim.h.BeginComment, http.MethodPost, small(7))[0]
	if made.State != comments.Open || !made.Shared || made.From != 7 || made.Said[0].Person != "" || made.Said[0].Text != "How small?" {
		t.Fatalf("Kim has %+v", made)
	}
	if got := ada.becomes(made.ID, in(comments.Open)); got.From != 11 || got.Lines != "Keep it small." || got.Said[0].Person != "kim" {
		t.Errorf("Ada has %+v", got)
	}

	sent := kim.pick(kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{made.ID}}), made.ID)
	if sent.State != comments.Given || sent.Receiver.Name != "Cache" {
		t.Errorf("Kim has %+v for %+v", sent, sent.Receiver)
	}
	asked := kim.answers(1, "line 7, `Keep it small.`:\n\nHow small?")
	if got := ada.now(made.ID); got.State != comments.Open {
		t.Errorf("Ada is told that %+v", got)
	}
	// What is said while the agent works is for its next turn.
	ada.threads(ada.h.AnswerComment, http.MethodPost, map[string]any{"text": "In MB."}, made.ID)
	kim.becomes(made.ID, func(t core.CommentThread) bool { return len(t.Said) == 2 })
	asked.say("--- comment 1\nTen entries.")
	for _, c := range []*waitingChats{kim, ada} {
		got := c.becomes(made.ID, func(t core.CommentThread) bool { return len(t.Said) == 3 })
		last := got.Said[2]
		if got.State != comments.Open || !last.Agent || last.Text != "Ten entries." || (last.Person == "kim") != (c == ada) {
			t.Errorf("after the answer there is %+v", got)
		}
	}
	kim.free()
	kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{made.ID}})
	kim.answers(2, "Person: In MB.").say("--- comment 2\nAbout one.")
	for _, c := range []*waitingChats{kim, ada} {
		c.becomes(made.ID, func(t core.CommentThread) bool { return t.State == comments.Answered && len(t.Said) == 4 })
	}
	testwait.For(t, func() bool {
		kept, err := kim.store.Comments().Threads()
		return err == nil && !slices.ContainsFunc(kept, func(t comments.Thread) bool { return len(t.Said) > 0 }) // all is at the server
	})

	ada.threads(ada.h.ChangeComment, http.MethodPatch, map[string]any{"resolved": true}, made.ID)
	kim.becomes(made.ID, in(comments.Resolved))
	if got := kim.pick(kim.threads(kim.h.AnswerComment, http.MethodPost, map[string]any{"text": "Not yet."}, made.ID), made.ID); got.State != comments.Open {
		t.Errorf("a resolved comment with something new is %+v", got)
	}
	ada.becomes(made.ID, func(t core.CommentThread) bool { return t.State == comments.Open && len(t.Said) == 5 })
	list := decodeResponse[core.CommentList](t, callRoute(t, ada.h.ListComments, http.MethodGet, "/comments", ""))
	if list.People["kim"].Name != "Kim" || len(list.People) != 2 {
		t.Errorf("the people are %+v", list.People)
	}
}

// While there is no connection, the answer of an agent is on its computer. It goes to the team
// with the next connection, and once.
func TestTeamComments_AnswerWithoutAConnection(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim, ada := s.computer("kim", kims), s.computer("ada", adas)
	made := kim.threads(kim.h.BeginComment, http.MethodPost, small(7))[0]
	kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{made.ID}})
	asked := kim.answers(1, "How small?")
	kim.relay().SetSendUp(nil)
	asked.say("--- comment 1\nTen entries.")
	kim.free()
	if got := kim.now(made.ID); got.State != comments.Answered || got.Said[1].Text != "Ten entries." {
		t.Errorf("Kim has %+v", got)
	}
	if got := ada.now(made.ID); len(got.Said) != 1 {
		t.Errorf("Ada has %+v", got)
	}
	kim.stop()
	kim.start()
	ada.becomes(made.ID, in(comments.Answered))
	got := kim.becomes(made.ID, in(comments.Answered))
	if len(got.Said) != 2 || len(ada.now(made.ID).Said) != 2 {
		t.Errorf("the answer is there more than once: %+v", got)
	}
}

// A spec that is in the app is of this computer only, and so are the comments on it.
func TestTeamComments_NotOnSpecsInTheApp(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim, ada := s.computer("kim", kims), s.computer("ada", adas)
	if err := os.Rename(filepath.Join(kim.folder, "specs"), filepath.Join(kim.folder, "notes")); err != nil {
		t.Fatal(err)
	}
	place := kim.h.SpecPlaces()[0]
	if err := kim.h.Workspaces.Specs().Ready(t.Context(), place); err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, filepath.Dir(place.Dir), "specs/cache.md", kims)
	if made := kim.threads(kim.h.BeginComment, http.MethodPost, small(7))[0]; made.Shared || made.From != 7 {
		t.Errorf("Kim has %+v", made)
	}
	if got := ada.threads(ada.h.ListComments, http.MethodGet, nil); len(got) != 0 {
		t.Errorf("Ada has %+v", got)
	}
}

// Source code does not leave the computer, and the header of a spec is not the same for all.
func TestTeamComments_WhatStaysHere(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim := s.computer("kim", kims)
	if err := os.WriteFile(filepath.Join(kim.folder, "cache.go"), []byte("package cache\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, on := range []map[string]any{
		{"path": "cache.go", "from": 1, "to": 1, "lines": "package cache", "text": "a secret"},
		{"path": "specs/cache.md", "from": 2, "to": 2, "lines": "title: Cache", "text": "a secret"},
	} {
		threads := kim.threads(kim.h.BeginComment, http.MethodPost, on)
		if got := threads[len(threads)-1]; got.Shared || got.From != on["from"] || got.State != comments.Open {
			t.Errorf("the comment on %s is %+v", on["path"], got)
		}
	}
	kim.threads(kim.h.BeginComment, http.MethodPost, small(7))
	there, err := s.store.ThreadsForRepo(t.Context(), "acme", commentRepo)
	if err != nil || len(there) != 1 {
		t.Errorf("the server has %+v (%v)", there, err)
	}
}

// A person who cannot read a repository, or is not signed in, comments for themselves.
func TestTeamComments_WithoutTheTeam(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim := s.computer("kim", kims)
	kim.threads(kim.h.BeginComment, http.MethodPost, small(7))

	bob := s.computer("bob", kims)
	bob.becomes(kim.threads(kim.h.ListComments, http.MethodGet, nil)[0].ID, in(comments.Open))
	for _, name := range []string{"cannot read it", "not signed in"} {
		c := newWaitingChatsOf(t, func(h *Handler) *core.Team {
			team := joinsAs(h, "")
			if name == "cannot read it" {
				team.Member, team.CannotRead = "bob", func(string) bool { return true }
			} else {
				h.SetHost(signedOut{h.Host()})
			}
			for _, there := range bob.relay().ThreadsForRepo(commentRepo) {
				said, err := json.Marshal(speccomment.Event{Type: coordinator.FrameSpecComment, Op: speccomment.OpCreate, Repo: commentRepo, Thread: &there}, jsonopt.Write)
				if err != nil {
					t.Fatal(err)
				}
				team.Comments.HandleInbound(said)
			}
			return team
		})
		c.folder = bob.folder
		c.start()
		if got := c.threads(c.h.BeginComment, http.MethodPost, small(7)); len(got) != 1 || got[0].Shared {
			t.Errorf("%s: there is %+v", name, got)
		}
		list := decodeResponse[core.CommentList](t, callRoute(t, c.h.ListComments, http.MethodGet, "/comments", ""))
		if named := slices.Equal(list.Unreadable, []string{commentRepo}); named != (name == "cannot read it") || list.People != nil {
			t.Errorf("%s: the page is told of %v and %v", name, list.Unreadable, list.People)
		}
	}
}

// signedOut is a server with a sign-in, whose browser is signed out.
type signedOut struct{ core.Host }

func (signedOut) SignIn() core.SignIn { return core.SignIn{Offered: true} }

// What earlier versions have written is where its lines are, or without a place.
func TestTeamComments_OfEarlierVersions(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	of := func(id, path, line string) speccomment.Thread {
		return speccomment.Thread{
			ID: id, OrgID: "acme", WorkspaceID: commentRepo, SpecPath: path, AuthorSub: "ada", Status: speccomment.StatusActive, CreatedAt: time.Now(),
			Anchor:   comments.AnchorOf(line+"\n", comments.Lines{From: 1, To: 1}, true),
			Comments: []speccomment.Comment{{ID: id + "1", ThreadID: id, AuthorSub: "ada", Body: "x"}},
		}
	}
	filed := of("4", "specs/cache.md", "Keep it small.")
	filed.Status = speccomment.StatusOutdated
	settled := of("3", "specs/cache.md", "Keep it small.")
	settled.Status, settled.Resolved = speccomment.StatusResolved, true
	for _, t := range []speccomment.Thread{of("1", "cache.md", "# Cache"), of("2", "specs/gone.md", "It was here."), settled, filed} {
		s.put(t)
	}
	c := s.computer("kim", kims)
	c.becomes("3", in(comments.Resolved))
	threads := c.threads(c.h.ListComments, http.MethodGet, nil)
	if len(threads) != 3 {
		t.Fatalf("there are %+v", threads)
	}
	if got := threads[0]; got.Path != "specs/cache.md" || got.From != 5 {
		t.Errorf("the first is %+v", got)
	}
	if got := threads[1]; got.Path != "specs/gone.md" || got.From != 0 || got.Lines != "It was here." {
		t.Errorf("the second is %+v", got)
	}
	if got := threads[2]; got.State != comments.Resolved || got.From != 7 {
		t.Errorf("the third is %+v", got)
	}
}

// The lines are those of the whole file, whatever is above them and wherever the spec is.
func TestTeamComments_KindsOfSpecs(t *testing.T) {
	t.Parallel()
	c := newCommentServer(t).computer("kim", kims)
	for path, text := range map[string]string{
		"specs/plain.md":        "# Plain\n\nKeep it small.\n",
		"specs/windows.md":      strings.ReplaceAll(kims, "\n", "\r\n"),
		"specs/.archive/old.md": kims,
	} {
		spectest.Write(t, c.folder, path, text)
	}
	for path, line := range map[string]int{"specs/plain.md": 3, "specs/windows.md": 7, "specs/.archive/old.md": 7} {
		on := small(line)
		on["path"] = path
		threads := c.threads(c.h.BeginComment, http.MethodPost, on)
		made := threads[len(threads)-1]
		if made.From != line || made.Lines != "Keep it small." || !made.Shared || made.Path != strings.Replace(path, "/.archive", "", 1) {
			t.Errorf("the comment on %s is %+v", path, made)
		}
	}
}

func TestTeamComments_Refused(t *testing.T) {
	t.Parallel()
	c := newCommentServer(t).computer("kim", kims)
	made := c.threads(c.h.BeginComment, http.MethodPost, small(7))[0]
	change := func(serve http.HandlerFunc, body string) *httptest.ResponseRecorder {
		return callRoute(t, serve, http.MethodPatch, "/comments/"+made.ID, body, "thread", made.ID)
	}
	for _, text := range []string{"", "Rewritten"} {
		wantResponse(t, change(c.h.ChangeComment, `{"comment":"`+made.Said[0].ID+`","text":"`+text+`"}`), http.StatusConflict, "comment_shared")
	}
	c.relay().SetSendUp(func(speccomment.Event) error { return errors.New("socket closed") })
	wantResponse(t, change(c.h.AnswerComment, `{"text":"More."}`), http.StatusBadGateway, "comment_not_sent")
	c.relay().SetSendUp(nil)
	wantResponse(t, change(c.h.ChangeComment, `{"resolved":true}`), http.StatusServiceUnavailable, "comments_unavailable")
	body := `{"path":"specs/cache.md","from":7,"to":7,"lines":"Keep it small.","text":"Again?"}`
	wantResponse(t, callRoute(t, c.h.BeginComment, http.MethodPost, "/comments", body), http.StatusServiceUnavailable, "comments_unavailable")
	if got := c.now(made.ID); got.State != comments.Open || len(got.Said) != 1 {
		t.Errorf("the comment is %+v", got)
	}
}

// A comment that a team shares goes to all of its computers, so it has a limit. The person hears
// what to do, and what an agent says is cut.
func TestTeamComments_TooLong(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	kim, ada := s.computer("kim", kims), s.computer("ada", kims)
	begin := func(lines, text string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]any{"path": "specs/cache.md", "from": 7, "to": 7, "lines": lines, "text": text}, jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		return callRoute(t, kim.h.BeginComment, http.MethodPost, "/comments", string(body))
	}
	say := func(thread, text string) *httptest.ResponseRecorder {
		return callRoute(t, kim.h.AnswerComment, http.MethodPost, "/comments/"+thread, `{"text":"`+text+`"}`, "thread", thread)
	}
	longest := strings.Repeat("a", speccomment.LongestText)
	wantResponse(t, begin("Keep it small.", longest+"a"), http.StatusBadRequest, "comment_too_long")
	wantResponse(t, begin(longest+"a", "How small?"), http.StatusBadRequest, "comment_lines_too_long")
	wantResponse(t, begin("Keep it small.", longest), http.StatusOK, "")
	made := kim.threads(kim.h.ListComments, http.MethodGet, nil)[0]
	ada.becomes(made.ID, in(comments.Open))

	kim.threads(kim.h.ChangeComment, http.MethodPatch, map[string]any{"resolved": true}, made.ID)
	wantResponse(t, say(made.ID, longest+"a"), http.StatusBadRequest, "comment_too_long")
	if got := kim.now(made.ID); got.State != comments.Resolved {
		t.Errorf("after an answer that was refused the thread is %s", got.State)
	}
	wantResponse(t, say(made.ID, longest), http.StatusOK, "")

	kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{made.ID}})
	kim.answers(1, longest).say("--- comment 1\n" + strings.Repeat("Because. ", 200_000))
	for _, c := range []*waitingChats{ada, kim} {
		got := c.becomes(made.ID, in(comments.Answered))
		if text := got.Said[len(got.Said)-1].Text; len(got.Said) != 3 || len(text) > speccomment.LongestText || !strings.HasSuffix(text, "\n\n(The rest is left out, because it is too long.)") {
			t.Errorf("there are %d comments, the last of %d letters that ends with %q", len(got.Said), len(text), text[max(0, len(text)-60):])
		}
	}
	testwait.For(t, func() bool {
		kept, err := kim.store.Comments().Threads()
		return err == nil && !slices.ContainsFunc(kept, func(t comments.Thread) bool { return len(t.Said) > 0 }) // all is at the server
	})
}

// crowded is a thread at the server that has so many bytes left.
func (s *commentServer) crowded(left int) speccomment.Thread {
	s.Helper()
	t := speccomment.Thread{
		ID: speccomment.NewID(), OrgID: "acme", WorkspaceID: commentRepo, SpecPath: "specs/cache.md", AuthorSub: "ada", Status: speccomment.StatusActive,
		Anchor: comments.AnchorOf(kims, comments.Lines{From: 7, To: 7}, true),
	}
	for range 2 {
		t.Comments = append(t.Comments, speccomment.Comment{ID: speccomment.NewID(), ThreadID: t.ID, AuthorSub: "ada", Body: "How small?"})
	}
	t.Comments[1].Body += strings.Repeat("?", speccomment.LargestThread-speccomment.Size(t)-left)
	s.put(t)
	return t
}

func (s *commentServer) put(t speccomment.Thread) {
	s.Helper()
	if err := s.store.PutThread(s.Context(), t); err != nil {
		s.Fatal(err)
	}
}

// A thread can be full. An agent that answers in it is heard on its own computer, and what it
// says elsewhere goes to the team.
func TestTeamComments_InAFullThread(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	full := s.crowded(0)
	kim, ada := s.computer("kim", kims), s.computer("ada", kims)
	kim.becomes(full.ID, in(comments.Open))
	wantResponse(t, callRoute(t, kim.h.AnswerComment, http.MethodPost, "/comments/"+full.ID, `{"text":"More."}`, "thread", full.ID),
		http.StatusConflict, "comment_thread_full")

	threads := kim.threads(kim.h.BeginComment, http.MethodPost, small(7))
	other := threads[slices.IndexFunc(threads, func(t core.CommentThread) bool { return t.ID != full.ID })].ID
	kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{full.ID, other}})
	kim.answers(1, "How small?").say("--- comment 1\nBecause.\n--- comment 2\nTen entries.")
	ada.becomes(other, in(comments.Answered))
	got := kim.becomes(full.ID, in(comments.Answered))
	if last := got.Said[len(got.Said)-1]; last.Text != "Because." {
		t.Errorf("the last comment is %q", last.Text)
	}
	if got := ada.now(full.ID); got.State != comments.Open {
		t.Errorf("Ada has a thread that is %s", got.State)
	}
}

// The server can have less of an answer than its agent said. When the connection ended before
// that was confirmed, the computer still knows it, and does not send it again and again.
func TestTeamComments_AnAnswerThatTheServerHasCut(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	crowded := s.crowded(3_000)
	kim := s.computer("kim", kims)
	kim.becomes(crowded.ID, in(comments.Open))
	kim.threads(kim.h.SendComments, http.MethodPost, map[string]any{"threads": []string{crowded.ID}})
	asked := kim.answers(1, "How small?")
	kim.relay().SetSendUp(nil)
	long := strings.Repeat("a", 10_000)
	asked.say("--- comment 1\n" + long)
	kim.free()
	answer, err := crowded.Admit(speccomment.Comment{ThreadID: crowded.ID, ParentID: crowded.Comments[1].ID, Agent: true, Body: long})
	if err != nil {
		t.Fatal(err)
	}
	answer.ID, answer.AuthorSub = speccomment.NewID(), "kim"
	crowded.Comments = append(crowded.Comments, answer)
	s.put(crowded)
	kim.stop()
	kim.start()
	got := kim.becomes(crowded.ID, func(t core.CommentThread) bool { return len(t.Said) == 3 && t.Said[2].Text == answer.Body })
	if len(answer.Body) >= len(long) || got.State != comments.Answered {
		t.Errorf("an answer of %d letters has %d, and the thread is %s", len(long), len(answer.Body), got.State)
	}
	testwait.For(t, func() bool {
		kept, err := kim.store.Comments().Threads()
		return err == nil && !slices.ContainsFunc(kept, func(t comments.Thread) bool { return len(t.Said) > 0 }) // nothing waits here
	})
}

// A thread from before there was a limit goes out with less of each text. What a person says in
// it is confirmed also when that is cut.
func TestTeamComments_InAThreadFromBeforeTheLimit(t *testing.T) {
	t.Parallel()
	s := newCommentServer(t)
	early := s.crowded(0)
	for range 60 {
		early.Comments = append(early.Comments, speccomment.Comment{ID: speccomment.NewID(), ThreadID: early.ID, AuthorSub: "ada", Body: strings.Repeat("b", 30_000)})
	}
	s.put(early)
	kim, long := s.computer("kim", kims), strings.Repeat("a", 10_000)
	kim.becomes(early.ID, in(comments.Open))
	said := kim.pick(kim.threads(kim.h.AnswerComment, http.MethodPost, map[string]any{"text": long}, early.ID), early.ID).Said
	if last := said[len(said)-1].Text; len(said) != 63 || !strings.HasPrefix(last, "aaaa") || len(last) >= len(long) {
		t.Errorf("there are %d comments, the last of %d letters", len(said), len(last))
	}
}
