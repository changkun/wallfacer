// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// computerWith returns this computer with rooms. Its folder for what is temporary has to be empty after
// the test.
func computerWith(t *testing.T) place.Place {
	t.Helper()
	temporary := t.TempDir()
	t.Cleanup(func() {
		if left, err := os.ReadDir(temporary); err != nil || len(left) > 0 {
			t.Errorf("there is still %v (%v)", left, err)
		}
	})
	return computer.With(nil, t.TempDir(), temporary)
}

// What CanLand says is what Land does.
func TestCopy_Land(t *testing.T) {
	t.Parallel()
	moved := func(err error) bool { return errors.Is(err, place.ErrMoved) }
	draft := func(name string) func(t *testing.T, folder string) {
		return func(t *testing.T, folder string) { write(t, folder, name, "a draft\n") }
	}
	blocked := func(err error) bool { _, ok := errors.AsType[*place.InTheWay](err); return ok }
	for name, c := range map[string]struct {
		before  func(t *testing.T, folder string)
		branch  string
		instead bool // the work has the commit of the branch in another form
		is      func(error) bool
		log     string
	}{
		"on the branch":              {before: draft("draft.txt"), log: "work.txt,init"},
		"the branch has more":        {before: func(t *testing.T, folder string) { commit(t, folder, "b.txt", "b\n") }, is: moved},
		"a draft of the same file":   {before: draft("work.txt"), is: blocked},
		"the branch is gone":         {branch: "gone", is: func(err error) bool { _, ok := errors.AsType[*place.NoBranch](err); return ok }},
		"instead":                    {instead: true, before: draft("draft.txt"), log: "work.txt,init"},
		"instead, and it has more":   {instead: true, before: func(t *testing.T, folder string) { commit(t, folder, "b.txt", "b\n") }, log: "b.txt,work.txt,init"},
		"instead of what is no more": {instead: true, before: func(t *testing.T, folder string) { git(t, folder, "reset", "-q", "--hard", "HEAD~1") }, is: moved},
		"instead, with a draft":      {instead: true, before: draft("work.txt"), is: blocked},
		"instead, and the rest conflicts": {instead: true, before: func(t *testing.T, folder string) { commit(t, folder, "work.txt", "more\n") }, is: func(err error) bool {
			conflict, ok := errors.AsType[*place.Conflict](err)
			return ok && conflict.Error() == "conflicts in work.txt"
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			folder := testrepo.New(t, "a.txt", "a\n")
			here := computerWith(t)
			dir := makeCopies(t, here, "t1", folder)[folder]
			work := here.Copy(folder, dir)
			home := place.Home{Branch: "main"}
			if c.branch != "" {
				home.Branch = c.branch
			}
			if c.instead {
				home.Instead = commit(t, folder, "work.txt", "in another form\n")
			}
			commit(t, dir, "work.txt", "work\n")
			var err error
			home.Commit, err = work.Deliver(t.Context())
			must(t, err)
			if c.before != nil {
				c.before(t, folder)
			}
			was := testrepo.Tip(t, folder, "main")
			can := work.CanLand(t.Context(), home)
			if testrepo.Tip(t, folder, "main") != was {
				t.Error("the question has moved the branch")
			}
			err = work.Land(t.Context(), home)
			if c.is != nil {
				if !c.is(err) || !c.is(can) || testrepo.Tip(t, folder, "main") != was {
					t.Errorf("the work lands: %v, and before: %v", err, can)
				}
				return
			}
			if can != nil || err != nil {
				t.Fatalf("the work does not land: %v, and before: %v", err, can)
			}
			if got := strings.ReplaceAll(git(t, folder, "log", "--format=%s"), "\n", ","); got != c.log || read(t, filepath.Join(folder, "work.txt")) != "work\n" {
				t.Errorf("the branch has %q, want %q", got, c.log)
			}
			must(t, work.Land(t.Context(), place.Home{Branch: "main", Commit: home.Commit})) // it is there already
		})
	}
}

func TestCopy_Land_Plain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "gone.txt"} {
		write(t, folder, name, "was\n")
	}
	here := computerWith(t)
	dir := makeCopies(t, here, "t1", folder)[folder]
	c := here.Copy(folder, dir)
	write(t, dir, "a.txt", "work\n")
	must(t, os.Remove(filepath.Join(dir, "gone.txt")))
	saved(t, c, "work")
	changes, err := c.Fit(ctx, place.Onto{})
	must(t, err)
	write(t, dir, "b.txt", "of a hook\n")
	write(t, dir, "installed.txt", "of a hook\n")
	home := place.Home{Files: changes.Files}
	must(t, c.CanLand(ctx, home))

	write(t, folder, "a.txt", "theirs\n")
	if err := c.Land(ctx, home); !errors.Is(err, place.ErrMoved) || err.Error() != "the folder has changed meanwhile: a.txt" {
		t.Errorf("somebody was faster, and the error is %v", err)
	}
	write(t, folder, "a.txt", "was\n")
	must(t, c.Land(ctx, home))
	if read(t, filepath.Join(folder, "a.txt")) != "work\n" || exists(filepath.Join(folder, "gone.txt")) {
		t.Error("the folder does not have the work")
	}
	if read(t, filepath.Join(folder, "b.txt")) != "was\n" || exists(filepath.Join(folder, "installed.txt")) {
		t.Error("the folder has got what came into the copy after the work")
	}
	must(t, os.RemoveAll(folder))
	if err := c.Land(ctx, home); err == nil {
		t.Error("the work is in a folder that is gone")
	}
}

func TestCopy_Receive(t *testing.T) {
	t.Parallel()
	eachKind(t, func(t *testing.T, here place.Place, folder string, lead place.Copy, dir string) {
		ctx := t.Context()
		saved(t, lead, "all of the lead")
		base, err := lead.Deliver(ctx)
		must(t, err)
		planned, err := here.Plan("t2", []string{folder})
		must(t, err)
		part := here.Copy(folder, planned[folder])
		_, err = part.Make(ctx, place.Origin{Branch: "task/y", From: dir}, base)
		must(t, err)
		commit(t, planned[folder], "part.txt", "part\n")
		changes, err := part.Fit(ctx, place.Onto{Commit: base, Branch: "the lead", Copy: dir})
		must(t, err)
		what := place.Part{Dir: planned[folder], Files: changes.Files, Message: "the part"}
		what.Commit, err = part.Deliver(ctx)
		must(t, err)
		must(t, lead.Receive(ctx, what))
		if read(t, filepath.Join(dir, "part.txt")) != "part\n" || git(t, dir, "status", "--porcelain") != "" {
			t.Error("the lead does not have the work of the part in a commit")
		}
		must(t, lead.Receive(ctx, what)) // a server that has stopped does it again
		if !lead.Plain() {
			what.Commit = "gone"
		} else if subject := git(t, dir, "log", "-1", "--format=%s"); subject != "the part" {
			t.Errorf("the last commit is %q", subject)
		}
		what.Dir = "gone"
		if err := lead.Receive(ctx, what); err == nil {
			t.Error("the lead has got what is not there")
		}
	})
}
