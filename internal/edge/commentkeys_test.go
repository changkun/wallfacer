// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

const (
	commentedRepo = "example.com/acme/app"
	commentedAt   = "git@example.com:acme/app.git"
)

// keyAt returns the key for comments that the repository host has, or nothing.
func keyAt(t *testing.T, host string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "-C", host, "for-each-ref", "--format=%(objectname)", "refs/wallfacer/access/comments").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// reading is what a computer knows whose person has this access to the repository host.
func reading(t *testing.T, host string, access testrepo.Access) (r *readable, folder string) {
	t.Helper()
	folder = testrepo.New(t, "a.md", "A")
	testrepo.Behind(t, folder, commentedAt, host, access)
	return &readable{ask: boardkey.Find, workspaces: func() ([]workspace.Workspace, error) {
		return []workspace.Workspace{{Folders: []string{folder}}}, nil
	}}, folder
}

// shown returns the keys that the server is told.
func shown(t *testing.T, r *readable) []string {
	t.Helper()
	m := r.manifest("laptop", "v1")()
	if len(m.Workspaces) != 1 || m.Workspaces[0].Remote != commentedRepo {
		t.Fatalf("the server is told %+v", m)
	}
	return m.Workspaces[0].CommentKeys
}

// A comment makes the key of a repository, and looking does not. Who may not push finds the
// one of somebody else.
func TestCommentKeys_TheFirstOne(t *testing.T) {
	host := testrepo.New(t, "a.md", "A")
	ada, _ := reading(t, host, testrepo.Write)
	bo, bos := reading(t, host, testrepo.Read)
	for _, r := range []*readable{ada, bo} {
		r.look(t.Context(), false)
		if keys := shown(t, r); len(keys) != 0 || keyAt(t, host) != "" {
			t.Fatalf("without a comment, a computer shows %v and the repository has %q", keys, keyAt(t, host))
		}
	}
	bo.makeFirstKey(t.Context(), commentedRepo)
	testrepo.Behind(t, bos, commentedAt, host, testrepo.Write)
	bo.look(t.Context(), true)
	bo.makeFirstKey(t.Context(), commentedRepo)
	if key := keyAt(t, host); key != "" {
		t.Errorf("a host that did not take a key was offered another one at once: %s", key)
	}

	ada.makeFirstKey(t.Context(), commentedRepo)
	first := keyAt(t, host)
	if first == "" || !ada.isNews() {
		t.Fatalf("the repository has the key %q, and the server is to be told: %v", first, ada.isNews())
	}
	if keys := shown(t, ada); !slices.Equal(keys, []string{first}) || ada.isNews() {
		t.Errorf("the server is told %v, want %s", keys, first)
	}
	ada.makeFirstKey(t.Context(), commentedRepo)
	bo.look(t.Context(), true)
	if keys := shown(t, bo); !slices.Equal(keys, []string{first}) || keyAt(t, host) != first {
		t.Errorf("somebody else finds %v, want %s", keys, first)
	}
}

// Of two computers that make a key at the same time, both have the one that the host took.
func TestCommentKeys_TwoAtOnce(t *testing.T) {
	host := testrepo.New(t, "a.md", "A")
	ada, _ := reading(t, host, testrepo.Write)
	bo, _ := reading(t, host, testrepo.Write)
	ada.look(t.Context(), false)
	bo.look(t.Context(), false)
	var both sync.WaitGroup
	for _, r := range []*readable{ada, bo} {
		both.Go(func() { r.makeFirstKey(t.Context(), commentedRepo) })
	}
	both.Wait()
	if first, second := shown(t, ada), shown(t, bo); len(first) != 1 || !slices.Equal(first, second) || first[0] != keyAt(t, host) {
		t.Errorf("the computers show %v and %v, and the repository has %s", first, second, keyAt(t, host))
	}

	// A key that is made while the host is asked stays known.
	cy, _ := reading(t, testrepo.New(t, "a.md", "A"), testrepo.Write)
	cy.look(t.Context(), false)
	cy.ask = func(ctx context.Context, folder string) (boardkey.Keys, error) {
		found, err := boardkey.Find(ctx, folder)
		cy.makeFirstKey(ctx, commentedRepo)
		return found, err
	}
	cy.look(t.Context(), true)
	if keys := shown(t, cy); len(keys) != 1 {
		t.Errorf("a key that was made during a question is not shown: %v", keys)
	}
}

// After a week the first computer that may push makes another key. All show the ones before
// it as well.
func TestCommentKeys_ANewOneEachWeek(t *testing.T) {
	host := testrepo.New(t, "a.md", "A")
	ada, _ := reading(t, host, testrepo.Write)
	bo, _ := reading(t, host, testrepo.Read)
	func() {
		_, folder := reading(t, host, testrepo.Write)
		t.Setenv("GIT_COMMITTER_DATE", time.Now().Add(-8*24*time.Hour).Format(time.RFC3339))
		if _, err := boardkey.RenewComments(t.Context(), folder, ""); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GIT_COMMITTER_DATE", time.Now().Format(time.RFC3339))
	}()
	old := keyAt(t, host)
	bo.look(t.Context(), false)
	if keys := shown(t, bo); !slices.Equal(keys, []string{old}) {
		t.Errorf("a computer that may not push shows %v, want the old one %s", keys, old)
	}
	ada.look(t.Context(), false)
	present := keyAt(t, host)
	if keys := shown(t, ada); present == old || !slices.Equal(keys, []string{present, old}) {
		t.Errorf("a computer that may push shows %v; the repository had %s and has %s", keys, old, present)
	}
	bo.look(t.Context(), true)
	ada.look(t.Context(), true)
	if keys := shown(t, bo); !slices.Equal(keys, []string{present, old}) || keyAt(t, host) != present {
		t.Errorf("an hour later a computer shows %v, want %s and %s", keys, present, old)
	}
}

// What a computer knows stays when it cannot find out more, and the log says so without a key.
func TestCommentKeys_KeptWhenSomethingFails(t *testing.T) {
	var log bytes.Buffer
	logger.Adopt(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { logger.Init("text") })
	host := testrepo.New(t, "a.md", "A")
	ada, _ := reading(t, host, testrepo.Write)
	ada.look(t.Context(), false)
	ada.makeFirstKey(t.Context(), commentedRepo)
	first := keyAt(t, host)

	next := strings.Repeat("ab", 20) // which another computer has put there, and has taken away since
	ada.ask = func(context.Context, string) (boardkey.Keys, error) { return boardkey.Keys{Comments: next}, nil }
	ada.look(t.Context(), true)
	if keys := shown(t, ada); !slices.Equal(keys, []string{first}) {
		t.Errorf("a computer that cannot read a key shows %v, want the last one %s", keys, first)
	}

	bo, _ := reading(t, host, testrepo.Read)
	bo.ask = func(context.Context, string) (boardkey.Keys, error) { return boardkey.Keys{}, nil }
	bo.look(t.Context(), false)
	bo.makeFirstKey(t.Context(), commentedRepo) // which the host refuses
	cy, _ := reading(t, host, testrepo.Write)
	cy.look(t.Context(), false)
	cy.workspaces = func() ([]workspace.Workspace, error) { return nil, errors.New("no list") }
	cy.asked[commentedRepo] = reply{yes: time.Now()}
	cy.makeFirstKey(t.Context(), commentedRepo) // which does not know the folder

	for _, want := range []string{"can be missing", "takes no key", "goes without a key"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log does not say %q:\n%s", want, &log)
		}
	}
	if strings.Contains(log.String(), first) || strings.Contains(log.String(), next) {
		t.Errorf("the log has a key:\n%s", &log)
	}
}

// commentsOf returns the first comments of the threads that a console shows.
func commentsOf(t *testing.T, s *workspaceServer) []string { return commentsIn(t, s, "app") }

func commentsIn(t *testing.T, s *workspaceServer, workspace string) []string {
	t.Helper()
	var all []string
	for _, th := range threadsIn(t, s, workspace) {
		all = append(all, th.Said[0].Text)
	}
	slices.Sort(all)
	return all
}

type shownThread struct {
	ID     string
	Shared bool
	Said   []struct{ Text string }
}

func threadsOf(t *testing.T, s *workspaceServer) []shownThread { return threadsIn(t, s, "app") }

func threadsIn(t *testing.T, s *workspaceServer, workspace string) []shownThread {
	t.Helper()
	var list struct{ Threads []shownThread }
	if err := json.Unmarshal(s.ask(http.MethodGet, "/api/o/local/w/"+workspace+"/comments").Body.Bytes(), &list, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	return list.Threads
}

// comment writes a comment in a console as soon as it is connected, and says whether a team
// has it.
func comment(t *testing.T, s *workspaceServer, workspace, text string) (shared bool) {
	t.Helper()
	var list struct{ Threads []shownThread }
	waittest.For(t, 15*time.Second, func() bool {
		w := s.send(http.MethodPost, "/api/o/local/w/"+workspace+"/comments", `{"path":"`+workspaceTestSpec+`","from":13,"to":13,"lines":"# Feature","text":"`+text+`"}`)
		return w.Code == http.StatusOK && json.Unmarshal(w.Body.Bytes(), &list, jsonopt.Read) == nil
	})
	return slices.ContainsFunc(list.Threads, func(th shownThread) bool { return th.Shared && th.Said[0].Text == text })
}

func bodies(threads []speccomment.Thread) []string {
	var all []string
	for _, th := range threads {
		all = append(all, th.Comments[0].Body)
	}
	slices.Sort(all)
	return all
}

// says writes a comment for the team.
func says(t *testing.T, s *workspaceServer, text string) {
	t.Helper()
	saysIn(t, s, "app", text)
}

func saysIn(t *testing.T, s *workspaceServer, workspace, text string) {
	t.Helper()
	if !comment(t, s, workspace, text) {
		t.Fatalf("%q is only on the own computer", text)
	}
}

// claims connects a program that says that its person can read the repository and has asked no
// host, and returns what it has once the server has answered. A computer with a version from
// before there were keys says the same.
func claims(t *testing.T, team *servertest.Team, m servertest.Member) *handler.CommentRelay {
	t.Helper()
	c, dir := m.Computer(), t.TempDir()
	got := newHandler(t, workspacetest.Manager(t, dir), &runnertest.MockRunner{}, dir).NewCommentRelay()
	answered := make(bell, 1)
	connector := client.NewConnector(client.Config{
		Access: func() (client.Access, bool) {
			return client.Access{URL: coordinator.Address(team.URL), Token: c.Token, Login: c.Account.ID}, true
		},
		OptedIn: func() bool { return true },
		Manifest: func() coordinator.Manifest {
			return coordinator.NewManifest(c.Account.ID, "v0", []coordinator.WorkspaceRef{{Remote: commentedRepo, Readable: true}}, nil)
		},
		OnInbound: func(frame []byte) { got.HandleInbound(frame); answered.ring() },
	})
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	running.Go(func() { connector.Run(ctx) })
	t.Cleanup(func() { stop(); running.Wait() })
	select {
	case <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("the program gets nothing from the server")
	}
	return got
}

// Bo may not push, and writes the first comment. Ada may, so hers makes the key. Both have all
// comments, and whoever only says that they can read the repository has none in the end.
func TestCommentKeys_InATeam(t *testing.T) {
	team, ada := servertest.New(t)
	bob, eve := team.Add("Bob"), team.Add("Eve")
	host := testrepo.New(t, "a.md", "A")
	his, folder := inTeam(t, team, bob, host)
	testrepo.Behind(t, folder, commentedAt, host, testrepo.Read)
	hers, _ := inTeam(t, team, ada, host)
	has := func(s *workspaceServer, want ...string) {
		t.Helper()
		waittest.For(t, 15*time.Second, func() bool { return slices.Equal(commentsOf(t, s), want) })
	}

	says(t, his, "from bob")
	has(his, "from bob")
	has(hers, "from bob")
	before := claims(t, team, eve)
	waittest.For(t, 15*time.Second, func() bool { return len(before.ThreadsForRepo(commentedRepo)) == 1 })
	if key := keyAt(t, host); key != "" {
		t.Errorf("somebody who may not push has made the key %s", key)
	}

	says(t, hers, "from ada")
	has(hers, "from ada", "from bob")
	has(his, "from ada", "from bob") // long before the hour is over, and then his is bound as well
	if keyAt(t, host) == "" {
		t.Error("a comment of somebody who may push has made no key")
	}
	if got := bodies(before.ThreadsForRepo(commentedRepo)); !slices.Equal(got, []string{"from bob"}) {
		t.Errorf("without the key, a program gets %v", got)
	}
	after := claims(t, team, eve)
	says(t, hers, "another one")
	has(his, "another one", "from ada", "from bob")
	if got := bodies(after.ThreadsForRepo(commentedRepo)); len(got) != 0 {
		t.Errorf("once there is a key, a program without it gets %v", got)
	}
}

// Settling a comment writes none, so it makes no key.
func TestCommentKeys_OnlyAComment(t *testing.T) {
	team, ada := servertest.New(t)
	host := testrepo.New(t, "a.md", "A")
	hers, folder := inTeam(t, team, ada, host)
	testrepo.Behind(t, folder, commentedAt, host, testrepo.Read)
	says(t, hers, "why?")
	waittest.For(t, 15*time.Second, func() bool { return len(commentsOf(t, hers)) == 1 })
	thread := threadsOf(t, hers)[0].ID

	// After a restart the computer does not know that the host has refused a key.
	hers.sc.Shutdown()
	testrepo.Behind(t, folder, commentedAt, host, testrepo.Write)
	hers.start()
	does := func(method, what string) {
		t.Helper()
		waittest.For(t, 15*time.Second, func() bool {
			return hers.send(method, "/api/o/local/w/app/comments/"+thread, what).Code == http.StatusOK
		})
	}
	for _, resolved := range []string{"true", "false"} {
		does(http.MethodPatch, `{"resolved":`+resolved+`}`)
	}
	if key := keyAt(t, host); key != "" {
		t.Errorf("a thread was settled, and the repository has the key %s", key)
	}
	does(http.MethodPost, `{"text":"because"}`)
	if key := keyAt(t, host); key == "" {
		t.Error("an answer has made no key")
	}
}
