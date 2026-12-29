// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// touched returns the files in the answer, each with the title of its task.
func touched(t *testing.T, f *api) (names []string) {
	t.Helper()
	for _, file := range decode[[]shipping.TouchedFile](t, f.do(http.MethodGet, "/files/touched", "")) {
		names = append(names, filepath.Base(file.Folder)+"/"+file.Path+": "+file.Task.Title)
	}
	return names
}

func TestTouchedFiles(t *testing.T) {
	t.Parallel()
	repo, notes := testrepo.New(t, "app", "app"), t.TempDir() // which is no repository
	setIdentity(t, repo)
	a := newManagedAPI(t, repo, notes)
	folder := a.folders(t)[0]
	name := filepath.Base(folder)
	ctx := context.Background()
	made := func(title string) *store.Task {
		task, err := a.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: title, CreatedBy: "alice", OrgID: "acme"})
		must(t, err)
		return task
	}
	if got := touched(t, a); got != nil {
		t.Errorf("before any task: %q", got)
	}

	// The commits of a task, from its base to its tip.
	base := testrepo.Tip(t, folder, "HEAD")
	must(t, os.Mkdir(filepath.Join(folder, "docs"), 0o755))
	commitFile(t, folder, "docs/plan.md", "one")
	commitFile(t, folder, "main.go", "one")
	commitFile(t, folder, "gone.go", "one")
	commitFile(t, folder, "later.go", "one")
	months := made("Months")
	must(t, a.s.UpdateTaskBaseCommitHashes(ctx, months.ID, map[string]string{folder: base}))
	must(t, a.s.UpdateTaskCommitHashes(ctx, months.ID, map[string]string{folder: testrepo.Tip(t, folder, "HEAD")}))
	// A task that a host has joined into one commit is known by the name in the message.
	hours := made("Hours")
	must(t, os.WriteFile(filepath.Join(folder, "hours of a day.go"), []byte("one"), 0o600))
	git(t, folder, "add", ".")
	git(t, folder, "commit", "-q", "-m", "hours (#3)\n\nTask: "+hours.ID.String()[:8]+" Hours\nAccepted-by: Anna Berg")
	// What somebody did after them is not the work of a task.
	commitFile(t, folder, "later.go", "two")
	git(t, folder, "rm", "-q", "gone.go")
	git(t, folder, "commit", "-q", "-m", "without it")
	must(t, os.WriteFile(filepath.Join(folder, "main.go"), []byte("two"), 0o600))

	a.signIn(t, "alice", "acme")
	if got, want := touched(t, a), []string{name + "/hours of a day.go: Hours", name + "/docs/plan.md: Months"}; !slices.Equal(got, want) {
		t.Errorf("touched are %q, want %q", got, want)
	}
	a.signIn(t, "bob", "globex")
	if got := touched(t, a); got != nil {
		t.Errorf("another person sees %q", got)
	}
}
