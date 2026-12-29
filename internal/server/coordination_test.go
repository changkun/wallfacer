// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"encoding/json/v2"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/teamboard"
)

const repo = "example.com/acme/app"

// sharing is a computer that is connected to share the comments of repo.
type sharing struct {
	t     *testing.T
	token string
	conn  *websocket.Conn
}

// connect opens the connection of a computer whose person can read repo, and reads the
// comments that are there.
func (e *edge) connect() *sharing {
	e.t.Helper()
	conn, resp, err := e.dial()
	if err != nil {
		e.t.Fatalf("the computer cannot connect: %v (%v)", err, resp)
	}
	s := &sharing{e.t, e.token, conn}
	e.t.Cleanup(func() { _ = conn.CloseNow() })
	s.canRead(repo)
	if ev := s.next(); ev.Op != speccomment.OpSync {
		e.t.Fatalf("the first event is %+v", ev)
	}
	return s
}

// canRead says what the person of the computer can read from now on.
func (s *sharing) canRead(repositories ...string) {
	s.t.Helper()
	var refs []coordinator.WorkspaceRef
	for _, r := range repositories {
		refs = append(refs, coordinator.WorkspaceRef{Remote: r, Readable: true})
	}
	s.send(coordinator.NewManifest("inst-"+s.token, "v1", refs, []string{"comments"}))
}

func (e *edge) dial() (*websocket.Conn, *http.Response, error) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(e.t.Context(), 10*time.Second)
	defer cancel()
	//nolint:bodyclose // Dial closes the body itself and hands back one that is safe to drop
	return websocket.Dial(ctx, coordinator.Address(e.base), &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + e.token}}})
}

func (s *sharing) send(frame any) {
	s.t.Helper()
	text, err := json.Marshal(frame, jsonopt.Write)
	if err == nil {
		err = s.conn.Write(s.t.Context(), websocket.MessageText, text)
	}
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *sharing) comment(text string) {
	s.t.Helper()
	s.send(speccomment.Event{Type: coordinator.FrameSpecComment, Op: speccomment.OpCreate, Repo: repo, Thread: &speccomment.Thread{
		SpecPath: "local/a.md", Comments: []speccomment.Comment{{Body: text}},
	}})
}

func (s *sharing) read() (speccomment.Event, error) { return readFrom[speccomment.Event](s) }

// readFrom reads the next frame that a computer gets.
func readFrom[T any](s *sharing) (frame T, err error) {
	ctx, cancel := context.WithTimeout(s.t.Context(), 10*time.Second)
	defer cancel()
	_, text, err := s.conn.Read(ctx)
	if err != nil {
		return frame, err
	}
	return frame, json.Unmarshal(text, &frame, jsonopt.Read)
}

func (s *sharing) next() speccomment.Event {
	s.t.Helper()
	ev, err := s.read()
	if err != nil {
		s.t.Fatal(err)
	}
	return ev
}

// says expects the next event to be a comment with a text, by a person.
func (s *sharing) says(who, text string) {
	s.t.Helper()
	ev := s.next()
	if ev.Thread == nil || len(ev.Thread.Comments) != 1 || ev.Thread.Comments[0].Body != text || ev.Thread.Comments[0].AuthorSub != who {
		s.t.Errorf("got %+v, want %q by %s", ev, text, who)
	}
}

func TestCoordination_SharesCommentsInAnOrganization(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	hers := w.join(t, carol, carol.me().Open).connect()
	first, second := w.join(t, ada, org).connect(), w.join(t, bob, org).connect()

	first.comment("why?")
	first.says(ada.me().ID, "why?")
	second.says(ada.me().ID, "why?")

	// The same repository in another organization is another conversation. Had
	// she got the comment of Ada, it would have come before her own.
	hers.comment("mine")
	hers.says(carol.me().ID, "mine")
}

// A computer that says that its person can read the repository gets a comment only with the
// key that is in there. It hears that there is one, and shows it once it has asked the host.
func TestCoordination_CommentsNeedTheKeyOfTheRepository(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	first, second := w.join(t, ada, org).connect(), w.join(t, bob, org).connect()
	shows := func(s *sharing, comments int) {
		t.Helper()
		s.send(coordinator.NewManifest("inst-"+s.token, "v2", []coordinator.WorkspaceRef{{Remote: repo, Readable: true, CommentKeys: []string{"key"}}}, []string{"comments"}))
		if ev := s.next(); ev.Op != speccomment.OpSync || len(ev.Threads) != comments {
			t.Errorf("with the key, a computer gets %+v, want %d threads", ev, comments)
		}
	}
	shows(first, 0)
	if got, err := readFrom[teamboard.Notice](second); err != nil || got.Type != teamboard.FrameKeys {
		t.Fatalf("the notice is %+v, %v", got, err)
	}
	shows(first, 0) // which is no news
	first.comment("secret")
	first.says(ada.me().ID, "secret")
	second.comment("mine")
	second.says(bob.me().ID, "mine")
	first.says(bob.me().ID, "mine")
	shows(second, 2)
}

// The names are those of the server, and of the organization that the comment is in.
func TestCoordination_NamesTheAuthors(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	hers := w.join(t, carol, carol.me().Open).connect()
	first, second := w.join(t, ada, org).connect(), w.join(t, bob, org).connect()
	adas, bobs := ada.me().ID, bob.me().ID
	named := func(s *sharing, want map[string]string) speccomment.Event {
		t.Helper()
		ev := s.next()
		got := map[string]string{}
		for id, p := range ev.People {
			got[id] = p.Name
		}
		if !maps.Equal(got, want) {
			t.Errorf("the event names %v, want %v", got, want)
		}
		return ev
	}

	// Bob claims to be somebody, and to know who Ada and Carol are.
	second.send(speccomment.Event{Type: coordinator.FrameSpecComment, Op: speccomment.OpCreate, Repo: repo,
		People: map[string]speccomment.Person{bobs: {Name: "The boss"}, adas: {Name: "Nobody"}, carol.me().ID: {Name: "Carol"}},
		Thread: &speccomment.Thread{SpecPath: "local/a.md", Comments: []speccomment.Comment{{Body: "why?"}}},
	})
	thread := named(first, map[string]string{bobs: "bob"}).Thread.ID
	named(second, map[string]string{bobs: "bob"})

	// A new name is on what was written before it, and stays when its person has left.
	bob.ask("PATCH", "/api/me/profile", NamePatch{Name: "Robert"}).ok()
	reply := speccomment.Event{Type: coordinator.FrameSpecComment, Op: speccomment.OpReply, Repo: repo, Comment: &speccomment.Comment{ThreadID: thread, Body: "because"}}
	first.send(reply)
	named(first, map[string]string{adas: "ada", bobs: "Robert"})
	ada.ask("DELETE", "/api/o/"+org+"/members/"+bobs, nil).ok()
	first.send(reply)
	named(first, map[string]string{adas: "ada", bobs: "Robert"})

	hers.comment("mine")
	named(hers, map[string]string{carol.me().ID: "carol"})
}

func TestCoordination_EndsWithTheMembership(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	first, laptop := w.join(t, ada, org).connect(), w.join(t, bob, org)
	open := laptop.connect()
	ada.ask("DELETE", "/api/o/"+org+"/members/"+bob.me().ID, nil).ok()

	open.comment("too late")
	if ev, err := open.read(); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("the connection of somebody who was removed goes on: %+v, %v", ev, err)
	}
	first.comment("they are gone")
	first.says(ada.me().ID, "they are gone")
	if _, resp, err := laptop.dial(); err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("they connect again: %v, %v", resp, err)
	}
}

// A database that is away for a moment says nothing about who belongs here. A
// connection goes on, and a new one is a fault of the server: a computer that
// was told that its token is not good would ask its person to sign in again.
func TestCoordination_OutlastsTheDatabase(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	who, laptop := ada.me().ID, w.join(t, ada, org)
	open := laptop.connect()

	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	*w.kept.people = *directory.New(pgtables.New(pool))

	open.comment("still here")
	open.says(who, "still here")
	if _, resp, err := laptop.dial(); err == nil || resp == nil || resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("a new connection: %v, %v", resp, err)
	}
}

func TestCoordination_NeedsAToken(t *testing.T) {
	w := newWorld(t)
	for _, token := range []string{"", "guessed"} {
		(&edge{t: t, base: w.url, token: token}).ask("GET", coordinator.Path, nil).refused(http.StatusUnauthorized, "sign_in_required")
	}
}
