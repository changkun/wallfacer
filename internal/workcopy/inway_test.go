// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy_test

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/workcopy"
)

// A folder that belongs to no repository is an error for whoever asks about it, and never an
// answer that says that all is well.
func TestCopy_InAFolderWithoutARepository(t *testing.T) {
	dir := t.TempDir()
	for name, do := range map[string]func() error{
		"unlock":        func() error { return workcopy.Unlock(t.Context(), dir) },
		"note":          func() error { _, err := workcopy.Note(t.Context(), dir); return err },
		"set a note":    func() error { return workcopy.SetNote(t.Context(), dir, []byte("a note")) },
		"only here":     func() error { _, err := (workcopy.Copy{Folder: dir, Dir: dir}).OnlyHere(t.Context()); return err },
		"drop branches": func() error { _, err := workcopy.DropBranches(t.Context(), dir); return err },
		"make": func() error {
			return (workcopy.Copy{Folder: dir, Dir: filepath.Join(t.TempDir(), "app")}).Make(t.Context(), "task/one", "main")
		},
	} {
		if err := do(); err == nil {
			t.Errorf("%s says nothing", name)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("the folder has %v, %v", left, err)
	}
}

// Something can stand where a copy keeps a file or where it reads one. A refresh says so, leaves
// the work, and does all of it once the way is free.
func TestRefresh_WhenSomethingIsInTheWay(t *testing.T) {
	for _, test := range []struct {
		at     string
		theirs bool // in the repository of the person
	}{
		{at: "index.lock"}, {at: "shallow"}, {at: "wallfacer-shallow"}, {at: "wallfacer-config"},
		{at: "shallow", theirs: true}, {at: "info/attributes", theirs: true},
	} {
		folder := aFolder(t)
		c := aCopy(t, folder, "one")
		write(t, c.Dir, "work.txt", "work\n")
		at := filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories, "app.git", test.at)
		if test.theirs {
			at = filepath.Join(folder, ".git", test.at)
		}
		must(t, os.RemoveAll(at))
		write(t, at, "a file", "")
		later := commit(t, folder, "later.txt", "later\n")
		if err := c.Refresh(t.Context()); err == nil {
			t.Errorf("nothing is said about a folder at %s", at)
		}
		same(t, "the work beside "+at, read(t, c.Dir, "work.txt"), "work\n")

		must(t, os.RemoveAll(at))
		must(t, c.Refresh(t.Context()))
		same(t, "main after "+at+" is free", git(t, c.Dir, "rev-parse", "main"), later)
	}
}

// An agent can write the configuration of its copy anew. The person is then the one of the
// account, and never the one that the agent has named.
func TestPersonOf_WhenAnAgentHasReplacedTheConfiguration(t *testing.T) {
	account := t.TempDir()
	write(t, account, "gitconfig", "[user]\n\tname = Ada\n\temail = ada@example.com\n")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(account, "gitconfig"))
	c := aCopy(t, aFolder(t), "one")
	write(t, filepath.Join(filepath.Dir(c.Dir), workcopy.Repositories, "app.git"), "config", "[core]\n\trepositoryformatversion = 0\n[user]\n\tname = Agent\n\temail = agent@example.com\n")
	if got, want := workcopy.PersonOf(t.Context(), c.Dir), (workcopy.Person{Name: "Ada", Email: "ada@example.com"}); got != want {
		t.Errorf("the person is %+v, want %+v", got, want)
	}
	if got := workcopy.PersonOf(t.Context(), t.TempDir()); got.Name == "Agent" {
		t.Errorf("the person elsewhere is %+v", got)
	}
}
