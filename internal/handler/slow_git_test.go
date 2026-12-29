// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
)

// slowGit puts a git before the real one that waits, once hold was called, until release is.
// Held says that somebody waits. With a word, hold is for the commands that have it.
type slowGit struct {
	t   *testing.T
	dir string
}

func newSlowGit(t *testing.T) *slowGit {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a script cannot stand in for git there")
	}
	git, err := exec.LookPath("git")
	must(t, err)
	g := &slowGit{t: t, dir: t.TempDir()}
	script := "#!/bin/sh\nhold='" + g.dir + "/hold'\n" +
		"slow() { [ -e \"$hold\" ] && case \"$*\" in *\"$(cat \"$hold\" 2>/dev/null)\"*) ;; *) false ;; esac; }\n" +
		"if slow \"$@\"; then : > '" + g.dir + "/held'; fi\n" +
		"while slow \"$@\"; do sleep 0.02; done\nexec '" + git + "' \"$@\"\n"
	must(t, os.WriteFile(filepath.Join(g.dir, "git"), []byte(script), 0o700)) //nolint:gosec // it is run
	t.Setenv("PATH", g.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return g
}

func (g *slowGit) hold(word string) {
	must(g.t, os.WriteFile(filepath.Join(g.dir, "hold"), []byte(word), 0o600))
}

func (g *slowGit) held() bool {
	_, err := os.Stat(filepath.Join(g.dir, "held"))
	return err == nil
}

func (g *slowGit) release() { must(g.t, os.RemoveAll(filepath.Join(g.dir, "hold"))) }

// askedSlowly has git take its time with a request about a waiting task. Answer lets git go
// on and returns the answer. What asks begins has ended before the server does.
func askedSlowly(t *testing.T, path string) (a *api, id uuid.UUID, asks *sync.WaitGroup, answer func() *httptest.ResponseRecorder) {
	t.Helper()
	g := newSlowGit(t)
	a, asks = newAPI(t), new(sync.WaitGroup)
	t.Cleanup(func() { g.release(); asks.Wait() })
	repo := newRepo(t)
	id = a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	a.r.onLook = func() {
		if err := exec.CommandContext(t.Context(), "git", "--version").Run(); err != nil {
			t.Error(err)
		}
	}
	g.hold("")
	answers := make(chan *httptest.ResponseRecorder, 1)
	asks.Go(func() { answers <- a.post(id, path, "") })
	waittest.For(t, waitLimit, g.held)
	return a, id, asks, func() *httptest.ResponseRecorder {
		g.release()
		return <-answers
	}
}

// While git answers a request about one task, every other request goes on, also one about the
// same task, which counts.
func TestSlowGit_HoldsUpNoOtherRequest(t *testing.T) {
	for path, refused := range map[string]string{"/test": "task_changed", "/sync": "task_not_stopped", "/done": "task_changed"} {
		t.Run(path, func(t *testing.T) {
			a, id, asks, answer := askedSlowly(t, path)
			other := a.seed(t, store.TaskStatusWaiting, "sess-2")
			quick := make(chan *httptest.ResponseRecorder, 2)
			asks.Go(func() {
				quick <- a.post(other, "/feedback", `{"message":"use a map"}`)
				quick <- a.do(http.MethodPatch, taskPath(id), `{"status":"cancelled"}`)
			})
			waittest.For(t, waitLimit, func() bool { return len(quick) == 2 })
			wantReply(t, <-quick, http.StatusOK, "resumed")
			wantReply(t, <-quick, http.StatusOK, "cancelled")

			wantReply(t, answer(), http.StatusConflict, `"code":"`+refused+`"`)
			if got := a.status(t, id); got != store.TaskStatusCancelled {
				t.Errorf("the cancelled task is %s", got)
			}
		})
	}
}

// Git also says at which lines the comments are that a person sends.
func TestSlowGit_OfCommentsHoldsUpNoOtherTask(t *testing.T) {
	g := newSlowGit(t)
	a, id, _ := changedTask(t)
	other := a.seed(t, store.TaskStatusWaiting, "sess-2")
	thread := a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "from": 4, "to": 4, "lines": "\treturn err", "text": "Wrap it."})[0]
	var asks sync.WaitGroup
	t.Cleanup(func() { g.release(); asks.Wait() })
	g.hold("")
	quick, slow := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	asks.Go(func() { slow <- a.post(id, "/feedback", `{"comments":["`+thread.ID+`"]}`) })
	waittest.For(t, waitLimit, g.held)
	asks.Go(func() { quick <- a.post(other, "/feedback", `{"message":"use a map"}`) })
	waittest.For(t, waitLimit, func() bool { return len(quick) == 1 })
	wantReply(t, <-quick, http.StatusOK, "resumed")
	g.release()
	wantReply(t, <-slow, http.StatusOK, "resumed")
	if told, _ := a.r.run(id); !strings.Contains(told.prompt, "**Comment 1** on `store.go`, line 4") {
		t.Errorf("the agent was told %q", told.prompt)
	}
}

// What git said is about the task as it was. When it has changed since and waits all the same,
// the person looks at it again.
func TestSlowGit_SaysNothingAboutATaskThatChanged(t *testing.T) {
	for _, path := range []string{"/test", "/sync", "/done"} {
		t.Run(path, func(t *testing.T) {
			a, id, _, answer := askedSlowly(t, path)
			must(t, a.s.UpdateTaskResult(t.Context(), id, "other work", "sess-1", "end_turn", 2))
			wantReply(t, answer(), http.StatusConflict, `"code":"task_changed"`)
			if got := a.status(t, id); got != store.TaskStatusWaiting {
				t.Errorf("the task is %s", got)
			}
			wantReply(t, a.post(id, path, ""), http.StatusOK, "")
		})
	}
}

// decidesSlowly has git take its time with a pass of an automation over a waiting task, at the
// commands that have the word. Goes on lets git answer, and returns when the pass has ended.
func decidesSlowly(t *testing.T, a *api, g *slowGit, automation, word string) (goesOn func()) {
	t.Helper()
	var asks sync.WaitGroup
	t.Cleanup(func() { g.release(); asks.Wait() })
	g.hold(word)
	asks.Go(func() { a.do(http.MethodPut, "/automation", `{"`+automation+`":true}`) })
	waittest.For(t, waitLimit, g.held)
	return func() {
		g.release()
		asks.Wait()
		a.settle(t)
	}
}

// Work that has changed while git was asked about it is not tested by what it was.
func TestAutomation_TestsNoWorkThatChangedMeanwhile(t *testing.T) {
	g, a, repo := newSlowGit(t), newAPI(t), newRepo(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	goesOn := decidesSlowly(t, a, g, "autotest", "")
	must(t, a.s.UpdateTaskResult(t.Context(), id, "other work", "sess-1", "end_turn", 2))
	goesOn()
	if _, tested := a.r.run(id); tested {
		t.Fatal("the work was tested by what it was before")
	}
	a.switchOn(t, "autotest")
	if run, _ := a.r.run(id); !strings.Contains(run.prompt, "other work") {
		t.Error("the next pass does not test the work as it is")
	}
}

// Work that has changed while git was asked about it is not accepted for what it was.
func TestAutomation_SubmitsNoWorkThatChangedMeanwhile(t *testing.T) {
	g, a, repo := newSlowGit(t), newAPI(t), newRepo(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	goesOn := decidesSlowly(t, a, g, "autosubmit", "")
	must(t, a.s.UpdateTaskResult(t.Context(), id, "other work", "sess-1", "end_turn", 2))
	goesOn()
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Fatalf("the task is %s", got)
	}
	a.switchOn(t, "autosubmit")
	if got := a.status(t, id); got != store.TaskStatusCommitting {
		t.Errorf("after the next pass the task is %s", got)
	}
}

// What git said about the state of a worktree does not hold for one that its agent has
// worked in since then: a rebase would abort what the agent has not finished.
func TestAutomation_SyncsNoWorkThatChangedMeanwhile(t *testing.T) {
	g, a := newSlowGit(t), newAPI(t)
	repo, _ := newClone(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, "task/a"))
	commitFile(t, repo, "new.txt", "new\n")
	git(t, repo, "push", "-q", "origin", "main")
	goesOn := decidesSlowly(t, a, g, "autosync", "rev-list")
	must(t, a.s.UpdateTaskResult(t.Context(), id, "other work", "sess-1", "end_turn", 2))
	goesOn()
	if a.r.wasSynced(id) {
		t.Fatal("the task was synced")
	}
	a.switchOn(t, "autosync")
	if !a.r.wasSynced(id) {
		t.Error("the task was not synced in the next pass")
	}
}
