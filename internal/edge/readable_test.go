// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/boardkey"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// checkout returns a folder of the repository with this address.
func checkout(t *testing.T, origin string) string {
	t.Helper()
	dir := testrepo.New(t, "a.md", "A")
	testrepo.AtHost(t, dir, origin, false) // which these tests do not ask
	return dir
}

// hosts plays the hosts of the repositories and the server that is told about them.
type hosts struct {
	readable

	mu        sync.Mutex
	list      []workspace.Workspace
	refuse    map[string]bool // by folder
	keys      map[string]string
	questions []string // the folders that were asked about
	connected bool
	told      [][]string
	shown     []teamboard.Found
}

func (h *hosts) Show(_ context.Context, all teamboard.Found) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.shown = append(h.shown, all)
}

func (h *hosts) Connected() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.connected }

func (h *hosts) Announce() {
	m := h.manifest("laptop", "v1")()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.told = append(h.told, m.Readable())
}

// after changes something, lets this time pass, and returns the questions meanwhile and what
// the server is told.
func (h *hosts) after(pass time.Duration, change func()) (questions []string, told [][]string) {
	h.mu.Lock()
	change()
	h.mu.Unlock()
	time.Sleep(pass)
	h.mu.Lock()
	defer h.mu.Unlock()
	questions, told = h.questions, h.told
	h.questions, h.told = nil, nil
	return questions, told
}

func TestReadable_FollowsWhatTheHostsSay(t *testing.T) {
	app, again := checkout(t, "git@example.com:acme/app.git"), checkout(t, "https://example.com/acme/app")
	secret, local := checkout(t, "https://example.com/acme/secret"), checkout(t, "/srv/git/app.git")
	synctest.Test(t, func(t *testing.T) {
		h := &hosts{refuse: map[string]bool{app: true, secret: true}, list: []workspace.Workspace{
			{ID: "one", Folders: []string{app, again, local}},
			{ID: "two", Folders: []string{again, secret, t.TempDir()}},
		}}
		h.workspaces = func(*workspace.Principal) ([]workspace.Workspace, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return slices.Clone(h.list), nil
		}
		h.ask = func(_ context.Context, folder string) (boardkey.Keys, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.questions = append(h.questions, folder)
			if h.refuse[folder] {
				return boardkey.Keys{}, errors.New("repository not found")
			}
			return boardkey.Keys{Boards: maps.Clone(h.keys)}, nil
		}
		begun, shared, changes := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)
		ctx, stop := context.WithCancel(t.Context())
		defer func() { stop(); synctest.Wait() }()
		go h.follow(ctx, h, begun, shared, changes)
		const its, others = "example.com/acme/app", "example.com/acme/secret"
		expect := func(when string, questions []string, told [][]string, asks int, want ...[]string) {
			t.Helper()
			if len(questions) != asks || !slices.EqualFunc(told, want, slices.Equal) {
				t.Errorf("%s: %d questions, %v, and the server is told %v; want %d and %v", when, len(questions), questions, told, asks, want)
			}
		}

		questions, told := h.after(time.Second, func() { changes <- struct{}{} })
		expect("without a connection", questions, told, 0)
		if h.refused(others) || h.has(its) {
			t.Error("there is an answer without a question")
		}
		// One way to the first repository works and the other does not.
		questions, told = h.after(time.Second, func() { h.connected = true; begun <- struct{}{} })
		expect("with a connection", questions, told, 3, []string{its})
		if !h.has(its) || h.refused(its) || h.has(others) || !h.refused(others) {
			t.Errorf("the person can read %v", h.asked)
		}
		questions, told = h.after(time.Second, func() { changes <- struct{}{} })
		expect("after a change of the workspaces", questions, told, 1) // about the refused one

		// The host is down for one question, and then for more.
		h.after(time.Second, func() { h.refuse[again] = true })
		questions, told = h.after(askEvery, func() {})
		expect("an hour later", questions, told, 3)
		questions, told = h.after(askEvery, func() {})
		expect("two hours later", questions, told, 3, nil)
		if !h.refused(its) {
			t.Error("the person can read the first repository without its host")
		}

		if last := h.shown[len(h.shown)-1]; len(h.shown) != 3 || len(last.Keys) != 0 || !slices.Equal(last.Refused, []string{its, others}) {
			t.Errorf("the server was shown %+v", h.shown)
		}

		// Another person has let them read the second one meanwhile.
		questions, told = h.after(askEvery, func() { h.refuse = nil })
		expect("with the access", questions, told, 2, []string{its, others})
		questions, told = h.after(time.Second, func() { h.list = h.list[:1]; changes <- struct{}{} })
		expect("without the second workspace", questions, told, 0, []string{its})

		// Somebody shares a board of the repository.
		h.shown = nil
		h.after(time.Second, func() { changes <- struct{}{} })
		if len(h.shown) != 0 {
			t.Errorf("nothing has changed, and the server is shown %+v", h.shown)
		}
		h.after(time.Second, func() { h.keys = map[string]string{"board": "key"}; shared <- struct{}{} })
		if len(h.shown) != 1 || h.shown[0].Keys[its]["board"] != "key" || len(h.shown[0].Refused) != 0 {
			t.Errorf("after a board was shared, the server is shown %+v", h.shown)
		}
	})
}

// The server is told the repository, and nothing about the machine: no folder and no host
// name, nor a repository that the person cannot read.
func TestReadable_SaysNothingAboutTheMachine(t *testing.T) {
	app, secret := checkout(t, "git@example.com:acme/app.git"), checkout(t, "git@example.com:acme/secret.git")
	r := &readable{
		workspaces: func(*workspace.Principal) ([]workspace.Workspace, error) {
			return []workspace.Workspace{{Folders: []string{app, secret, t.TempDir()}}}, nil
		},
		ask: func(_ context.Context, folder string) (boardkey.Keys, error) {
			if folder == secret {
				return boardkey.Keys{}, errors.New("repository not found")
			}
			return boardkey.Keys{}, nil
		},
	}
	r.look(t.Context(), false)
	text, err := json.Marshal(r.manifest("inst_1", "dev")(), jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"manifest","instance_id":"inst_1","version":"dev","workspaces":[{"remote":"example.com/acme/app","readable":true}],"capabilities":["comments"]}`
	if string(text) != want {
		t.Errorf("manifest = %s\nwant       %s", text, want)
	}
}

// From a start on, a server learns what the person can read in all of the workspaces, also in
// those that nobody has opened, and the console which one it is that they cannot.
func TestReadable_ReachesTheServer(t *testing.T) {
	server, at := teamServer(t)
	s := newWorkspaceServer(t)
	for _, name := range []string{"app", "secret"} {
		folder, _ := s.add(name, store.TaskStatusBacklog)
		testrepo.Init(t, folder)
		testrepo.AtHost(t, folder, "git@example.com:acme/"+name+".git", name == "app")
	}
	join(t, joining.In(filepath.Join(s.configDir, ".env")), server, "e-1")
	s.start()
	got := arrives(t, at.reads)
	if len(got) == 0 {
		got = arrives(t, at.reads) // after the hosts were asked
	}
	if !slices.Equal(got, []string{"example.com/acme/app"}) {
		t.Errorf("the server is told of %v", got)
	}
	for name, want := range map[string]string{"app": `"unreadable":[]`, "secret": `"unreadable":["example.com/acme/secret"]`} {
		if w := s.ask(http.MethodGet, "/api/o/local/w/"+name+"/spec-comments"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("of %s, the console is told %d %s, want %s", name, w.Code, w.Body, want)
		}
	}
	comment := func(name string) int {
		req := `{"op":"create","spec":"` + workspaceTestSpec + `","body":"Why?","start_line":1,"end_line":1}`
		return s.send(http.MethodPost, "/api/o/local/w/"+name+"/spec-comments", req).Code
	}
	if code := comment("app"); code != http.StatusAccepted {
		t.Errorf("a comment that others can read is answered with %d", code)
	}
	if code := comment("secret"); code != http.StatusServiceUnavailable {
		t.Errorf("a comment that the server would drop is answered with %d", code)
	}
}

// A computer that wakes up after a weekend asks again before it says anything. The reading of
// a time that stands still during sleep has "m=" in its text.
func TestReadable_CountsTheTimeAsleep(t *testing.T) {
	app := checkout(t, "git@example.com:acme/app.git")
	r := &readable{
		workspaces: func(*workspace.Principal) ([]workspace.Workspace, error) {
			return []workspace.Workspace{{Folders: []string{app}}}, nil
		},
		ask: func(context.Context, string) (boardkey.Keys, error) { return boardkey.Keys{}, nil },
	}
	r.look(t.Context(), false)
	if yes := r.asked["example.com/acme/app"].yes.String(); strings.Contains(yes, "m=") || !r.has("example.com/acme/app") {
		t.Errorf("the host said yes at %s", yes)
	}
}
