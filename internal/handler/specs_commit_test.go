// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// newSpecRepo is a dispatch fixture whose workspace is a git repository that
// holds the given validated specs and a file the user has staged.
func newSpecRepo(t *testing.T, specs ...string) *dispatchFixture {
	t.Helper()
	f := newDispatchFixture(t)
	f.ws = initGitTestRepo(t)
	f.h = newHandler(t, f.store, f.runner, t.TempDir(), []string{f.ws}, nil)
	for _, path := range specs {
		writeTestSpec(t, f.ws, path, testSpecValidated)
	}
	runGit(t, f.ws, "add", "-A")
	runGit(t, f.ws, "commit", "--allow-empty", "-qm", "specs")
	writeTestSpec(t, f.ws, "notes.txt", "the user's")
	runGit(t, f.ws, "add", "notes.txt")
	return f
}

// wantCommit checks that the last commit has the subject and changes the files,
// of which one that moved is two, and that only the user's file is left to commit.
func (f *dispatchFixture) wantCommit(t *testing.T, subject string, files ...string) {
	t.Helper()
	if got := gitOutput(t, f.ws, "log", "-1", "--format=%s", "--name-only", "--no-renames"); got != subject+"\n\n"+strings.Join(files, "\n") {
		t.Errorf("last commit = %q, want %q with %v", got, subject, files)
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain"); got != "A  notes.txt" {
		t.Errorf("status = %q, want only the user's staged file", got)
	}
}

// TestSpecCommits_Lifecycle sends specs to the board, takes one back and lets
// the task of the other finish. Each step commits the specs it changed.
func TestSpecCommits_Lifecycle(t *testing.T) {
	t.Parallel()
	const a, b = "specs/local/a.md", "specs/local/b.md"
	f := newSpecRepo(t, a, b)

	f.dispatch(t, false, a, b)
	f.wantCommit(t, "specs: dispatch 2 specs", a, b)

	wantResponse(t, f.post(t, "undispatch", false, a), http.StatusOK, "")
	f.wantCommit(t, a+": undispatch", a)

	done := f.tasks(t)[0]
	if done.SpecSourcePath != b {
		done = f.tasks(t)[1]
	}
	core.SpecCompletionHook(func() []spec.Place { return spectest.In(f.ws) }, nil)(done)
	f.wantCommit(t, b+": mark complete", b)
	if got := readSpec(t, f.ws, b).Status; got != spec.StatusComplete {
		t.Errorf("status = %q, want complete", got)
	}
}

// TestSpecCommits_UndoKeepsTheTask lets a chat edit a spec that is on the
// board, and undoes that. The spec stays linked to its task, and the task
// stays as it was.
func TestSpecCommits_UndoKeepsTheTask(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t, path)
	taskID := f.dispatch(t, false, path).Dispatched[0].TaskID

	agent := newTurnFixtureWithStore(t, f.store, []string{f.ws}, scriptedTurn{
		stdout: agentReply("s1", "Extended."),
		onLaunch: func() {
			writeTestSpec(t, f.ws, path, readTestFile(t, f.ws, path)+"\nMore detail.\n")
		},
	})
	agent.sendAccepted(t, map[string]any{"message": "say more"})
	wantResponse(t, callRoute(t, agent.h.UndoPlanningRound, http.MethodPost, "/api/agent/undo", ""), http.StatusOK, path)

	if s := readSpec(t, f.ws, path); s.DispatchedTaskID == nil || *s.DispatchedTaskID != taskID || strings.Contains(s.Body, "More detail") {
		t.Errorf("spec = %+v, want the old text and the link to %s", s, taskID)
	}
	if tasks := f.tasks(t); len(tasks) != 1 || tasks[0].Status != "backlog" {
		t.Errorf("tasks = %+v, want the task in the backlog", tasks)
	}
	if msgs := agent.messages(t); msgs[1].PlanRound != 1 {
		t.Errorf("messages = %+v, want one planning round", msgs)
	}
}

// TestSpecCommits_UnarchiveAnswersTheStatus brings back an archived spec with
// the status it had, and says which that is.
func TestSpecCommits_UnarchiveAnswersTheStatus(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t)
	writeTestSpec(t, f.ws, path, specInStatus(spec.StatusComplete))
	runGit(t, f.ws, "add", path)
	runGit(t, f.ws, "commit", "-qm", "finished spec", "--", path)
	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, `"status":"archived"`)
	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"complete"`)
	if got := readSpec(t, f.ws, path).Status; got != spec.StatusComplete {
		t.Errorf("status = %q, want complete", got)
	}
}

// TestSpecCommits_ArchiveValidated archives a validated spec with a validated one below it, which
// nobody has built, and brings both back. A task that is open keeps both, and the answer has the path
// of the spec that it belongs to.
func TestSpecCommits_ArchiveValidated(t *testing.T) {
	t.Parallel()
	const path, below = "specs/local/a.md", "specs/local/a/b.md"
	f := newSpecRepo(t, path, below)
	f.dispatch(t, false, below)
	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusConflict, `"spec_path":"`+below+`"`)
	wantResponse(t, f.post(t, "undispatch", false, below), http.StatusOK, "")

	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, `"status":"archived"`)
	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"validated"`)
	if got := readSpec(t, f.ws, below).Status; got != spec.StatusValidated {
		t.Errorf("the spec below is %q, want validated again", got)
	}
}
