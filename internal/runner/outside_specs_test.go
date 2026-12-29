// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_AnAgentIsToldWhereSpecsAre checks what the agent of a task knows of specs that are not
// where their paths seem to lead: nothing while there are none.
func TestEdge_AnAgentIsToldWhereSpecsAre(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, mgr, _ := newManagedBench(t, repo, among(rule{Match: "", Replies: []reply{says("one"), says("two"), says("three")}}))
	told := func() string {
		b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "Greet"}))
		return b.told(len(b.taskLaunches()) - 1)
	}
	if got := told(); strings.Contains(got, "specs") {
		t.Errorf("without specs the agent is told %q", got)
	}
	inApp := mgr.Specs().InApp(repo)
	if err := mgr.Specs().Ready(t.Context(), inApp); err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, filepath.Dir(inApp.Dir), "specs/local/a.md", spectest.Validated)
	if got := told(); !strings.Contains(got, "are in "+inApp.Dir+", outside the repository") {
		t.Errorf("of specs in the app the agent is told %q", got)
	}
	if err := mgr.Specs().Forget(repo); err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, repo, "docs/specs/local/a.md", spectest.Validated)
	if err := mgr.KeepSpecsIn(repo, specplace.Choice{Folder: "docs/specs"}); err != nil {
		t.Fatal(err)
	}
	if got := told(); !strings.Contains(got, "are in its folder docs/specs.") {
		t.Errorf("of specs in another folder the agent is told %q", got)
	}
}
