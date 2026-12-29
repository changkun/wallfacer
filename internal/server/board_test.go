// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/signin"
)

// A viewer has the board of an organization open.
type viewer struct {
	t      *testing.T
	events chan [2]string // name and data; closed when the server ends the stream
}

func (b *browser) watch(org string) *viewer {
	b.t.Helper()
	return b.follow("/api/o/" + org + "/board")
}

// follow opens a stream.
func (b *browser) follow(path string) *viewer {
	b.t.Helper()
	resp, err := b.Do(request(b.t, "GET", b.base+path, nil))
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = resp.Body.Close() })
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		b.t.Fatalf("the stream: %s, %s", resp.Status, resp.Header.Get("Content-Type"))
	}
	v := &viewer{b.t, make(chan [2]string)}
	ctx := b.t.Context()
	go func() {
		defer close(v.events)
		var event [2]string
		for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
			if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				event[0] = name
			} else if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				event[1] = data
				select {
				case v.events <- event:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return v
}

// next returns the next event that says something.
func (v *viewer) next() (name, data string, open bool) {
	v.t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case event, open := <-v.events:
			if event[0] != "heartbeat" {
				return event[0], event[1], open
			}
		case <-timeout:
			v.t.Fatal("nothing comes")
		}
	}
}

func expect[T any](v *viewer, name string) (got T) {
	v.t.Helper()
	event, data, _ := v.next()
	if err := json.Unmarshal([]byte(data), &got, jsonopt.Read); event != name || err != nil {
		v.t.Fatalf("the event is %s %s, want %s (%v)", event, data, name, err)
	}
	return got
}

// people expects the members with those who have a computer connected marked.
func (v *viewer) people(want string) {
	v.t.Helper()
	var got []string
	for _, p := range expect[[]TeamPerson](v, "people") {
		if p.Connected {
			p.Name += "*"
		}
		got = append(got, p.Name)
	}
	if strings.Join(got, " ") != want {
		v.t.Errorf("the people are %v, want %s", got, want)
	}
}

func (s *sharing) show(name string, tasks ...coordinator.SharedTask) {
	s.t.Helper()
	s.send(coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: "one", Name: name, Shown: true, Repositories: []string{repo}, Tasks: tasks})
}

func TestBoard_ShowsWhatMembersWorkOn(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	w.join(t, ada, org).connect()
	view := ada.watch(org)
	view.people("ada* bob")

	laptop := w.join(t, bob, org)
	open := laptop.connect()
	view.people("ada* bob*")
	since := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	open.show("App", coordinator.SharedTask{ID: "a", Title: "Add a parser", Status: "waiting", NeedsPerson: true, Since: since, Pulls: []string{"https://github.com/acme/app/pull/7"}})
	got := expect[TeamWorkspace](view, "workspace")
	if got.Name != "App" || got.Person != bob.me().ID || len(got.Tasks) != 1 {
		t.Fatalf("got %+v", got)
	}
	if task := got.Tasks[0]; task.Title != "Add a parser" || task.Status != "waiting" || !task.NeedsPerson || !task.Since.Equal(since) || len(task.Pulls) != 1 {
		t.Errorf("the task is %+v", task)
	}

	// Whoever comes later gets everything that is there, and then the people.
	late := bob.watch(org)
	if first := expect[TeamWorkspace](late, "workspace"); first.ID != got.ID {
		t.Errorf("got %+v", first)
	}
	late.people("ada* bob*")

	open.show("App")
	if next := expect[TeamWorkspace](view, "workspace"); next.ID != got.ID || len(next.Tasks) != 0 {
		t.Errorf("got %+v", next)
	}
	open.send(coordinator.SharedWork{Type: coordinator.FrameWork, Workspace: "one"})
	if gone := expect[TeamWorkspaceGone](view, "gone"); gone.ID != got.ID {
		t.Errorf("gone is %+v", gone)
	}

	open.show("App")
	expect[TeamWorkspace](view, "workspace")
	_ = open.conn.CloseNow()
	expect[TeamWorkspaceGone](view, "gone")
	view.people("ada* bob")
}

// A computer can come back before the server has noticed that it was away. What the
// old connection does from then on is no matter.
func TestBoard_AComputerThatComesBackCounts(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	w.join(t, ada, org).connect()
	laptop := w.join(t, bob, org)
	old := laptop.connect()
	view := ada.watch(org)
	view.people("ada* bob*")
	old.show("Before")
	expect[TeamWorkspace](view, "workspace")

	fresh := laptop.connect()
	expect[TeamWorkspaceGone](view, "gone")
	fresh.show("After")
	if got := expect[TeamWorkspace](view, "workspace"); got.Name != "After" {
		t.Errorf("got %+v", got)
	}
}

// The end of the old connection takes nothing from the new one. When the server sees
// that end is not to be seen from outside.
func TestTeamBoard_ALateGoodbyeIsNoMatter(t *testing.T) {
	b := newTeamBoard()
	laptop := directory.Edge{ID: "laptop", Person: directory.Person{ID: "bob"}, Org: directory.Organization{ID: "acme"}}
	old, now := b.join(laptop), b.join(laptop)
	now.Show(coordinator.SharedWork{Workspace: "one", Name: "App", Shown: true})
	old.leave()
	if work, connected := b.in("acme", "bob"); len(work) != 1 || !connected["bob"] {
		t.Errorf("there is %v by %v", work, connected)
	}
	now.leave()
	if work, connected := b.in("acme", "bob"); len(work)+len(connected) != 0 {
		t.Errorf("there is still %v by %v", work, connected)
	}
}

// Everything on the board comes from programs of others.
func TestBoard_ShowsNothingThatCannotBeShown(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	w.join(t, ada, org).connect()
	open := w.join(t, bob, org).connect()
	view := ada.watch(org)
	view.people("ada* bob*")
	long := strings.Repeat("ä", 500)
	tasks := []coordinator.SharedTask{
		{ID: "a", Title: long, Status: "waiting", Pulls: []string{"javascript:alert(1)", "https://example.com/1", "http://example.com/2"}},
		{ID: "b", Title: "of another kind", Status: "exploded"},
		{Title: "without a name", Status: "done"},
	}
	for range 2 * coordinator.MostSharedTasks {
		tasks = append(tasks, coordinator.SharedTask{ID: "c", Title: "one of many", Status: "backlog"})
	}
	open.show(long, tasks...)
	got := expect[TeamWorkspace](view, "workspace")
	if n := len([]rune(got.Name)); n != 200 {
		t.Errorf("the name of the workspace has %d letters", n)
	}
	if len(got.Tasks) != coordinator.MostSharedTasks || got.Tasks[1].ID != "c" {
		t.Fatalf("there are %d tasks, the second is %+v", len(got.Tasks), got.Tasks[1])
	}
	if first := got.Tasks[0]; len([]rune(first.Title)) != 200 || !strings.HasSuffix(first.Title, "…") || len(first.Pulls) != 1 || first.Pulls[0] != "https://example.com/1" {
		t.Errorf("the first task is %+v", first)
	}
}

func TestBoard_StaysInTheOrganization(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	hers := w.join(t, carol, carol.me().Open).connect()
	view, own := ada.watch(org), carol.watch(carol.me().Open)
	view.people("ada bob")
	own.people("carol*")
	hers.show("Secret")
	expect[TeamWorkspace](own, "workspace")
	w.join(t, bob, org).connect()
	view.people("ada bob*") // and nothing of hers before it
	carol.ask("GET", "/api/o/"+org+"/board", nil).refused(http.StatusNotFound, "not_found")
}

// The console opens it over the connection that carries all of its streams. Only a page
// of this server gets one, because the browser sends the session along with it.
func TestBoard_OverTheConnectionOfAPage(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	dial := func(origin string) (*websocket.Conn, *http.Response, error) {
		//nolint:bodyclose // Dial closes the body itself and hands back one that is safe to drop
		return websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(w.url, "http")+"/api/live",
			&websocket.DialOptions{HTTPClient: &ada.Client, HTTPHeader: http.Header{"Origin": {origin}}})
	}
	if _, resp, err := dial("https://evil.example.com"); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("a page of another site gets %v, %v", resp, err)
	}
	conn, _, err := dial(w.url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"open":1,"path":"/api/o/`+org+`/board"}`)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for text := ""; !strings.Contains(text, "event: people"); {
		_, piece, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("after %q: %v", text, err)
		}
		text += string(piece)
	}
}

// An office is a server that is asked without a network, for the tests in which time passes.
type office struct {
	*testing.T
	*http.ServeMux
	dir *directory.Directory
}

func newOffice(t *testing.T) *office {
	kept := inMemory()
	s, err := New(t.Context(), kept.people, kept.boards, nil, "http://localhost:8080")
	if err != nil {
		t.Fatal(err)
	}
	o := &office{t, http.NewServeMux(), kept.people}
	s.Mount(o.ServeMux)
	return o
}

// arrive signs a person in and returns their session.
func (o *office) arrive(name string) string {
	o.Helper()
	session, err := o.dir.SignIn(o.Context(), "company", signin.Identity{Issuer: "https://login.example.com", Subject: name, Name: name})
	if err != nil {
		o.Fatal(err)
	}
	return session
}

func (o *office) ask(session, method, path, body string) answer {
	return o.answer(&http.Cookie{Name: "wallfacer_session", Value: session}, "", method, path, body)
}

// asEdge asks as the computer with a token.
func (o *office) asEdge(token, method, path, body string) answer {
	return o.answer(&http.Cookie{}, token, method, path, body)
}

func (o *office) answer(session *http.Cookie, token, method, path, body string) answer {
	req := httptest.NewRequestWithContext(o.Context(), method, "http://localhost:8080"+path, strings.NewReader(body))
	req.AddCookie(session)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	o.ServeHTTP(w, req)
	return answer{t: o.T, what: method + " " + path, status: w.Code, body: w.Body.Bytes()}
}

// team has two people sign in, and the first of them make an organization that the second
// joins. It returns their sessions and the address of the organization.
func (o *office) team() (ada, bob, org string) {
	o.Helper()
	ada, bob = o.arrive("ada"), o.arrive("bob")
	org = "/api/o/" + read[OrganizationPlace](o.ask(ada, "POST", "/api/o", `{"name": "The Team"}`)).Slug
	_, secret, _ := strings.Cut(read[Invitation](o.ask(ada, "POST", org+"/invitations", "")).Link, "/invite/")
	o.ask(bob, "POST", "/api/invitations/"+secret, "").ok()
	return ada, bob, org
}

// watch opens a stream, and returns where its answer will be once it has ended.
func (o *office) watch(session, path string) *atomic.Pointer[answer] {
	var seen atomic.Pointer[answer]
	go func() { seen.Store(new(o.ask(session, "GET", path, ""))) }()
	return &seen
}

// What somebody sees ends when they are signed out or are no member any more, also
// when nothing on it changes.
func TestBoard_EndsWithTheMembership(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := newOffice(t)
		ada, bob, org := o.team()
		his, hers := o.watch(bob, org+"/board"), o.watch(ada, org+"/board")
		time.Sleep(time.Hour)
		if his.Load() != nil || hers.Load() != nil {
			t.Fatal("the board ends while they may see it")
		}
		o.ask(ada, "DELETE", org+"/members/"+read[Profile](o.ask(bob, "GET", "/api/me/profile", "")).ID, "").ok()
		time.Sleep(askAgain)
		synctest.Wait()
		if his.Load() == nil || hers.Load() != nil {
			t.Fatal("the board ends for the member who stays, or not for the one who is removed")
		}
		o.ask(ada, "POST", "/api/signout", "").ok()
		time.Sleep(askAgain)
		synctest.Wait()
		end := hers.Load()
		if end == nil {
			t.Fatal("the board goes on for somebody who is signed out")
		}
		// The members changed once, and nothing else was worth a word.
		if n := strings.Count(string(end.body), "event: people"); n != 2 {
			t.Errorf("the people were sent %d times", n)
		}
	})
}
