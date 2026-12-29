// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// roadmapOf is a roadmap with a row for each spec, whose cell for the status is given after its
// path.
func roadmapOf(pathsAndCells ...string) string {
	var b strings.Builder
	b.WriteString("# Specs\n\n| Spec | Status | Delivers |\n|---|---|---|\n")
	for i := 0; i < len(pathsAndCells); i += 2 {
		path := strings.TrimPrefix(pathsAndCells[i], "specs/")
		fmt.Fprintf(&b, "| [%s](%s) | %s | Drafted |\n", path, path, pathsAndCells[i+1])
	}
	return b.String()
}

// wantRoadmap checks the roadmap of the workspace.
func (f *dispatchFixture) wantRoadmap(t *testing.T, when string, pathsAndCells ...string) {
	t.Helper()
	if got, want := readTestFile(t, f.ws, "specs/README.md"), roadmapOf(pathsAndCells...); got != want {
		t.Errorf("%s, the roadmap is\n%s\nwant\n%s", when, got, want)
	}
}

// TestSpecRows_FollowTheButtons presses each button of a spec. The row of the spec says the new
// status in the same commit, and the roadmap stays as it is when the status does.
func TestSpecRows_FollowTheButtons(t *testing.T) {
	t.Parallel()
	const path, other = "specs/local/a.md", "specs/local/other.md"
	for _, tc := range []struct {
		action, before, cell, after string
	}{
		{"validate", specInStatus(spec.StatusDrafted), "`drafted`", "Validated"},
		{"stale", specInStatus(spec.StatusComplete), "**Complete**", "Stale"},
		{"unstale", specInStatus(spec.StatusStale), "Stale", "Drafted"},
		{"force-complete", specInStatus(spec.StatusTesting), "Testing", "**Complete**"},
		{"migrate", "# A document\n", "(status unset)", "Drafted"},
		{"stale", specInStatus(spec.StatusValidated), "Drafted", "Stale"}, // the row was not kept up to date
		{"stale", specInStatus(spec.StatusValidated), "Validated in part", "Validated in part"},
		{"dismiss-stale", specInStatus(spec.StatusComplete), "`complete`", "`complete`"},
	} {
		t.Run(tc.action+" of "+tc.cell, func(t *testing.T) {
			t.Parallel()
			f := newSpecRepo(t)
			f.commitSpecTexts(t, map[string]string{
				"specs/README.md": roadmapOf(path, tc.cell, other, "Drafted"), path: tc.before, other: specInStatus(spec.StatusDrafted),
			})
			wantResponse(t, transitionSpec(t, f.h, tc.action, path), http.StatusOK, "")
			f.wantRoadmap(t, "after "+tc.action, path, tc.after, other, "Drafted")
			changed := []string{path}
			if tc.after != tc.cell {
				changed = []string{"specs/README.md", path}
			}
			f.wantCommit(t, gitOutput(t, f.ws, "log", "-1", "--format=%s"), changed...)
		})
	}
}

// TestSpecRows_NoTable changes the status of a spec beside a roadmap that has no table of them.
func TestSpecRows_NoTable(t *testing.T) {
	t.Parallel()
	const path, roadmap = "specs/local/a.md", "# Specs\r\n\r\n- [a](local/a.md): Drafted\r\n\r\n| [a](local/a.md) |\r\n|---|\r\n| Drafted |"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{"specs/README.md": roadmap, path: specInStatus(spec.StatusDrafted)})
	wantResponse(t, transitionSpec(t, f.h, "validate", path), http.StatusOK, "")
	f.wantCommit(t, path+": mark validated", path)
	if got := readTestFile(t, f.ws, "specs/README.md"); got != roadmap {
		t.Errorf("the roadmap is %q, want it as it was", got)
	}
}

// TestSpecRows_FollowTheBoard sends the specs below a parent to the board, takes one back and
// lets the task of another land.
func TestSpecRows_FollowTheBoard(t *testing.T) {
	t.Parallel()
	const root, mid, leaf, draft = "specs/local/r.md", "specs/local/r/mid.md", "specs/local/r/mid/leaf.md", "specs/local/r/draft.md"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{
		"specs/README.md": roadmapOf(root, "Validated", mid, "Drafted", leaf, "Validated", draft, "Drafted"),
		root:              testSpecValidated, mid: testSpecDrafted, leaf: testSpecValidated, draft: testSpecDrafted,
	})
	f.dispatch(t, false, root)
	f.wantCommit(t, "specs: dispatch 3 specs", "specs/README.md", draft, mid, leaf)
	f.wantRoadmap(t, "dispatched", root, "Validated", mid, "Validated", leaf, "Validated", draft, "Validated")

	wantResponse(t, transitionSpec(t, f.h, "stale", draft), http.StatusOK, "")
	wantResponse(t, f.post(t, "undispatch", false, draft), http.StatusOK, "")
	f.wantCommit(t, draft+": undispatch", "specs/README.md", draft)
	f.wantRoadmap(t, "taken back", root, "Validated", mid, "Validated", leaf, "Validated", draft, "Validated")

	for _, task := range f.tasks(t) {
		if task.SpecSourcePath == leaf {
			SpecCompletionHook(func() []spec.Place { return spectest.In(f.ws) }, nil)(task)
		}
	}
	f.wantCommit(t, leaf+": mark complete", "specs/README.md", leaf)
	f.wantRoadmap(t, "landed", root, "Validated", mid, "Validated", leaf, "**Complete**", draft, "Validated")
}

// TestSpecRows_DispatchThatFails puts the rows back with the specs when no task could be made.
func TestSpecRows_DispatchThatFails(t *testing.T) {
	t.Parallel()
	const root, mid, leaf = "specs/local/r.md", "specs/local/r/mid.md", "specs/local/r/mid/leaf.md"
	backend, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewStore(t, failOnUnsavableBackend{backend})
	if err != nil {
		t.Fatal(err)
	}
	f := newDispatchFixtureWithStore(t, s)
	texts := map[string]string{
		"specs/README.md": roadmapOf(root, "Validated", mid, "Drafted", leaf, "Validated"),
		root:              testSpecValidated, mid: testSpecDrafted, leaf: testSpecValidated + "\nunsavable\n",
	}
	for path, text := range texts {
		writeTestSpec(t, f.ws, path, text)
	}
	wantResponse(t, f.post(t, "dispatch", false, root), http.StatusInternalServerError, "task_not_saved")
	for path, want := range texts {
		if got := readTestFile(t, f.ws, path); got != want {
			t.Errorf("%s = %q, want it as it was", path, got)
		}
	}
}

// TestSpecRows_FollowTheDriftCheck lets a task land whose changes differ much from its spec. The
// rows follow into the test and out of it, with that of the spec that depends on it.
func TestSpecRows_FollowTheDriftCheck(t *testing.T) {
	t.Parallel()
	const dependent = "specs/local/dep.md"
	ws := newDriftWorkspace(t)
	writeFanoutSpec(t, ws, "local/dep.md", "validated", "Dep.", []string{driftSource}, nil)
	writeTestSpec(t, ws, "specs/README.md", roadmapOf(driftSource, "Validated", dependent, "Validated"))
	runGit(t, ws, "add", "specs/")
	runGit(t, ws, "commit", "-m", "a roadmap")

	f := &dispatchFixture{ws: ws}
	completeTask(ws, funcTester(func(spec.DriftTestInput) (spec.DriftVerdict, error) {
		f.wantRoadmap(t, "in the test", driftSource, "Testing", dependent, "Validated")
		return driftLarge, nil
	}), "HEAD", "HEAD")
	f.wantRoadmap(t, "after the verdict", driftSource, "Stale", dependent, "Stale")
	if got := gitOutput(t, ws, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want nothing to commit", got)
	}
	if got := gitOutput(t, ws, "show", "--name-only", "--format=", "HEAD"); got != "specs/README.md\n"+dependent+"\n"+driftSource {
		t.Errorf("the commit of the verdict has %q", got)
	}
}
