// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// A fitting is a repository and a copy of it. The copy has one commit, of work.txt, and nothing else.
type fitting struct {
	t                   *testing.T
	folder, origin, dir string
	c                   place.Copy
	began, work         string
}

func fits(t *testing.T) *fitting {
	t.Helper()
	f := &fitting{t: t, folder: testrepo.New(t, "a.txt", "a\n")}
	f.origin = testrepo.Publish(t, f.folder)
	f.began = testrepo.Tip(t, f.folder, "HEAD")
	here := computerWith(t)
	f.dir = makeCopies(t, here, "t1", f.folder)[f.folder]
	f.c = here.Copy(f.folder, f.dir)
	f.work = commit(t, f.dir, "work.txt", "work\n")
	return f
}

// fit brings the copy up to date and puts the work on something.
func (f *fitting) fit(onto place.Onto) error {
	f.t.Helper()
	must(f.t, f.c.Refresh(f.t.Context(), ofTask))
	onto.Branch = "main"
	changes, err := f.c.Fit(f.t.Context(), onto)
	if len(changes.Files) > 0 || changes.Diff != "" {
		f.t.Errorf("a copy with commits has the changes %+v", changes)
	}
	return err
}

// has checks the first lines of the commits in the copy, from the newest to the oldest.
func (f *fitting) has(want ...string) {
	f.t.Helper()
	if got := strings.Split(git(f.t, f.dir, "log", "--format=%s", "--topo-order"), "\n"); !slices.Equal(got, want) {
		f.t.Errorf("the copy has the commits %q, want %q", got, want)
	}
}

// published has the remote get the work on a branch, and the folder know of it.
func (f *fitting) published(commit, branch string) {
	f.t.Helper()
	_, err := f.c.Deliver(f.t.Context())
	must(f.t, err)
	git(f.t, f.folder, "push", "-q", "origin", commit+":refs/heads/"+branch)
}

func (f *fitting) conflicts(err error, want place.Conflict) {
	f.t.Helper()
	got, ok := errors.AsType[*place.Conflict](err)
	if !ok {
		f.t.Fatalf("the work fits, or the error is %v", err)
	}
	if got.Error() != "conflicts in "+strings.Join(want.Files, ", ") || got.With != want.With || got.Branch != want.Branch || got.From != want.From || got.Merge != want.Merge {
		f.t.Errorf("the conflict is %+v, want %+v", got, want)
	}
	if got.Work != testrepo.Tip(f.t, f.dir, "HEAD") || len(got.Came) == 0 || f.c.Whole(f.t.Context()) != nil {
		f.t.Errorf("the work is at %s and %q came, and the copy is %v", got.Work, got.Came, f.c.Whole(f.t.Context()))
	}
}

func TestCopy_Fit(t *testing.T) {
	t.Parallel()
	t.Run("in one line", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		must(t, f.fit(place.Onto{Commit: f.began}))
		if testrepo.Tip(t, f.dir, "HEAD") != f.work {
			t.Error("the commits are others where nothing came in")
		}
		later := commit(t, f.folder, "later.txt", "later\n")
		must(t, f.fit(place.Onto{Commit: later, Published: "task/x"})) // which the remote does not have
		f.has("work.txt", "later.txt", "init")
	})
	t.Run("with what is not committed", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		write(t, f.dir, "draft.txt", "draft\n")
		must(t, f.fit(place.Onto{Commit: commit(t, f.folder, "later.txt", "later\n"), Loose: true}))
		f.has("work.txt", "later.txt", "init")
		write(t, f.dir, "a.txt", "draft\n")
		last := commit(t, f.folder, "a.txt", "theirs\n")
		if conflict, ok := errors.AsType[*place.Conflict](f.fit(place.Onto{Commit: last, Loose: true})); !ok || !slices.Equal(conflict.Files, []string{"a.txt"}) {
			t.Errorf("the conflict is %+v", conflict)
		}
		if got := git(t, f.dir, "status", "--porcelain"); got != "M a.txt\n?? draft.txt" {
			t.Errorf("what was not committed is %q", got)
		}
	})
	t.Run("all of it", func(t *testing.T) { // of a branch that goes on the one of the remote
		t.Parallel()
		f := fits(t)
		there := theirs(t, f.origin, "theirs.txt", "theirs\n")
		git(t, f.folder, "fetch", "-q")
		commit(t, f.folder, "mine.txt", "mine\n")
		here := computerWith(t)
		f.dir = makeCopies(t, here, "t1", f.folder)[f.folder]
		f.c = here.Copy(f.folder, f.dir)
		must(t, f.fit(place.Onto{Commit: there, All: true}))
		f.has("mine.txt", "theirs.txt", "init")
	})
}

func TestCopy_Fit_Conflict(t *testing.T) {
	t.Parallel()
	f := fits(t)
	commit(t, f.dir, "a.txt", "mine\n")
	onto := commit(t, f.folder, "a.txt", "theirs\n")
	f.conflicts(f.fit(place.Onto{Commit: onto}), place.Conflict{Files: []string{"a.txt"}, With: onto, Branch: "main"})
	f.has("a.txt", "work.txt", "init")

	// The person has taken the commit out of the branch that the work was begun at.
	f = fits(t)
	taken := commit(t, f.folder, "taken.txt", "taken out later\n")
	here := computerWith(t)
	f.dir = makeCopies(t, here, "t1", f.folder)[f.folder]
	f.c = here.Copy(f.folder, f.dir)
	commit(t, f.dir, "a.txt", "mine\n")
	git(t, f.folder, "reset", "-q", "--hard", f.began)
	onto = commit(t, f.folder, "a.txt", "theirs\n")
	f.conflicts(f.fit(place.Onto{Commit: onto}), place.Conflict{Files: []string{"a.txt"}, With: onto, Branch: "main", From: taken})
}

// Others can have the commits of the work, so none of them goes.
func TestCopy_Fit_Published(t *testing.T) {
	t.Parallel()
	t.Run("the base is merged", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		f.published(f.work, "theirs")
		commit(t, f.dir, "more.txt", "more\n")
		must(t, f.fit(place.Onto{Commit: commit(t, f.folder, "later.txt", "later\n"), Published: "theirs", Head: f.work}))
		f.has("Merge main", "later.txt", "more.txt", "work.txt", "init")
	})
	t.Run("the agent has written its commits anew", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		f.published(f.work, "task/x")
		git(t, f.dir, "commit", "-q", "--amend", "-m", "anew")
		must(t, f.fit(place.Onto{Commit: f.began, Published: "task/x", Head: f.work}))
		f.has("Replace the earlier commits", "work.txt", "anew", "init")
	})
	t.Run("somebody has pushed to it", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		f.published(f.work, "task/x")
		other := clone(t, f.origin)
		git(t, other, "switch", "-q", "task/x")
		commit(t, other, "work.txt", "theirs\n")
		git(t, other, "push", "-q", "origin", "task/x")
		git(t, f.folder, "fetch", "-q")
		commit(t, f.dir, "more.txt", "more\n")
		must(t, f.fit(place.Onto{Commit: f.began, Published: "task/x"}))
		f.has("Merge task/x", "work.txt", "more.txt", "work.txt", "init")

		f = fits(t)
		f.published(f.work, "task/x")
		other = clone(t, f.origin)
		git(t, other, "switch", "-q", "task/x")
		there := commit(t, other, "work.txt", "theirs\n")
		git(t, other, "push", "-q", "origin", "task/x")
		git(t, f.folder, "fetch", "-q")
		commit(t, f.dir, "work.txt", "mine\n")
		f.conflicts(f.fit(place.Onto{Commit: f.began, Published: "task/x"}), place.Conflict{Files: []string{"work.txt"}, With: there, Branch: "task/x", Merge: true})
	})
	t.Run("it is left from an earlier attempt", func(t *testing.T) {
		t.Parallel()
		f := fits(t)
		git(t, f.folder, "switch", "-q", "-c", "old")
		commit(t, f.folder, "work.txt", "old\n")
		git(t, f.folder, "push", "-q", "origin", "old:task/x")
		must(t, f.fit(place.Onto{Commit: f.began, Published: "task/x"}))
		f.has("Replace the earlier attempt", "work.txt", "work.txt", "init")
		if got := read(t, filepath.Join(f.dir, "work.txt")); got != "work\n" {
			t.Errorf("the work is %q", got)
		}
	})
}

// A pull request can be merged without the last commits of the work. They go on top of what the host
// has made of the others.
func TestCopy_Fit_Merged(t *testing.T) {
	t.Parallel()
	merged := func(t *testing.T) (*fitting, string) {
		t.Helper()
		f := fits(t)
		f.published(f.work, "task/x")
		squashed := theirs(t, f.origin, "work.txt", "work\n")
		git(t, f.folder, "fetch", "-q")
		return f, squashed
	}
	t.Run("the rest goes on", func(t *testing.T) {
		t.Parallel()
		f, squashed := merged(t)
		commit(t, f.dir, "work.txt", "work\nand more\n")
		for range 2 { // the second time there is nothing to do
			must(t, f.fit(place.Onto{Commit: squashed, Published: "task/x", Head: f.work, Merged: squashed}))
			if got := read(t, filepath.Join(f.dir, "work.txt")); got != "work\nand more\n" {
				t.Errorf("the work is %q", got)
			}
		}
	})
	t.Run("the rest conflicts", func(t *testing.T) {
		t.Parallel()
		f, squashed := merged(t)
		last := theirs(t, f.origin, "work.txt", "theirs\n")
		git(t, f.folder, "fetch", "-q")
		commit(t, f.dir, "work.txt", "work\nand more\n")
		f.conflicts(f.fit(place.Onto{Commit: last, Head: f.work, Merged: squashed}), place.Conflict{Files: []string{"work.txt"}, With: last, Branch: "main", Merge: true})
	})
	t.Run("into another branch", func(t *testing.T) {
		t.Parallel()
		f, squashed := merged(t)
		must(t, f.fit(place.Onto{Commit: f.began, Head: f.work, Merged: squashed}))
		f.has("work.txt", "init")
	})
}

func TestCopy_Fit_Fails(t *testing.T) {
	t.Parallel()
	for name, onto := range map[string]place.Onto{
		"no such base":              {Commit: "gone"},
		"no such base, moved loose": {Commit: "gone", Loose: true},
		"no such head":              {Merged: "gone", Head: "gone", Published: "task/x"},
		"no such published head":    {Head: "gone", Published: "task/x"},
		"all of it":                 {Commit: "gone", All: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := fits(t)
			f.published(f.work, "task/x")
			write(t, f.dir, "draft.txt", "draft\n")
			if err := f.fit(onto); err == nil {
				t.Error("the work fits on a commit that is not there")
			}
			f.has("work.txt", "init")
			if got := git(t, f.dir, "status", "--porcelain"); got != "?? draft.txt" {
				t.Errorf("the copy has %q", got)
			}
		})
	}
	f := fits(t)
	must(t, os.RemoveAll(filepath.Join(f.dir, ".git")))
	must(t, os.RemoveAll(repositoryOf(f.dir)))
	for _, loose := range []bool{true, false} {
		if _, err := f.c.Fit(t.Context(), place.Onto{Commit: f.began, Loose: loose}); err == nil {
			t.Error("a copy without a repository fits")
		}
	}
}

func TestCopy_Fit_Plain(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := t.TempDir()
	write(t, folder, "a.txt", "a\n")
	write(t, folder, "gone.txt", "gone\n")
	write(t, folder, "sub/b.txt", "b\n")
	here := computerWith(t)
	dir := makeCopies(t, here, "t1", folder)[folder]
	c := here.Copy(folder, dir)
	if got, err := c.Fit(ctx, place.Onto{}); err != nil || len(got.Files) > 0 || got.Diff != "" {
		t.Errorf("without work the folder gets %+v (%v)", got, err)
	}
	if back, err := c.IsBack(ctx); !back || err != nil {
		t.Errorf("the folder does not have all: %v (%v)", back, err)
	}
	write(t, dir, "a.txt", "work\n")
	write(t, dir, "sub/b.txt", "work\n")
	must(t, os.Remove(filepath.Join(dir, "gone.txt")))
	saved(t, c, "work")
	got, err := c.Fit(ctx, place.Onto{})
	if want := []string{"a.txt", "gone.txt", "sub/b.txt"}; err != nil || !slices.Equal(slices.Sorted(slices.Values(got.Files)), want) || !strings.Contains(got.Diff, "deleted file mode") {
		t.Errorf("the folder gets %+v (%v), want %q", got, err, want)
	}
	if back, err := c.IsBack(ctx); back || err != nil || read(t, filepath.Join(folder, "a.txt")) != "a\n" {
		t.Errorf("the folder has the work: %v (%v)", back, err)
	}

	write(t, folder, "sub/b.txt", "theirs\n")
	must(t, os.Remove(filepath.Join(folder, "a.txt")))
	_, err = c.Fit(ctx, place.Onto{})
	clash, ok := errors.AsType[*place.Clash](err)
	if !ok || clash.Error() != "somebody else has changed a.txt, sub/b.txt" || clash.Theirs[0].At != "" || read(t, filepath.Join(dir, filepath.FromSlash(clash.Theirs[1].At))) != "theirs\n" {
		t.Fatalf("the error is %v (%+v)", err, clash)
	}
	if got, err := c.Fit(ctx, place.Onto{}); err != nil || len(got.Files) != 3 {
		t.Errorf("once the agent has seen them, the folder gets %+v (%v)", got, err)
	}

	other := makeCopies(t, here, "t2", folder)[folder]
	write(t, other, "sub/b.txt", "of another part\n")
	if _, err := c.Fit(ctx, place.Onto{Copy: other}); err == nil || !strings.Contains(err.Error(), "sub/b.txt") {
		t.Errorf("another copy has the file as well, and the error is %v", err)
	}
	must(t, os.RemoveAll(folder))
	if _, err := c.Fit(ctx, place.Onto{}); err == nil {
		t.Error("the work fits into a folder that is gone")
	}
	if back, err := c.IsBack(ctx); back || err == nil {
		t.Error("a folder that is gone has the work")
	}
}

func TestCopy_IsBack_OfARepository(t *testing.T) {
	t.Parallel()
	if back, err := fits(t).c.IsBack(t.Context()); back || err != nil {
		t.Errorf("the files say that the commits are back: %v (%v)", back, err)
	}
}

func TestCopy_Reword(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := fits(t)
	f.published(f.work, "task/x")
	commit(t, f.dir, "more.txt", "more\n")
	messages := func(published string, want ...string) {
		t.Helper()
		got, err := f.c.Messages(ctx, f.began, published)
		for i := range got {
			got[i] = strings.TrimSpace(got[i])
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("the messages are %q (%v), want %q", got, err, want)
		}
	}
	messages("", "work.txt", "more.txt")
	messages("gone", "work.txt", "more.txt")
	messages("task/x", "more.txt")
	tip, err := f.c.Reword(ctx, f.began, "task/x", []string{"add more.txt\n\nAs asked."})
	if err != nil || tip != testrepo.Tip(t, f.dir, "HEAD") || git(t, f.folder, "log", "-1", "--format=%B", tip) != "add more.txt\n\nAs asked." {
		t.Errorf("the last commit is %s (%v)", tip, err)
	}
	f.has("add more.txt", "work.txt", "init")
	if _, err := f.c.Reword(ctx, f.began, "", nil); err == nil {
		t.Error("two commits have got no message")
	}
	must(t, os.Remove(filepath.Join(f.folder, ".git", "HEAD")))
	if _, err := f.c.Messages(ctx, f.began, "task/x"); err == nil {
		t.Error("nothing says what others have, and there are messages")
	}
	if _, err := f.c.Reword(ctx, f.began, "task/x", nil); err == nil {
		t.Error("nothing says what others have, and there are new messages")
	}
}

func TestCopy_Reword_Plain(t *testing.T) {
	t.Parallel()
	here := computerWith(t)
	c, dir := oneCopy(t, here, t.TempDir())
	if got, err := c.Messages(t.Context(), "", ""); len(got) > 0 || err != nil {
		t.Errorf("a plain copy has the messages %q (%v)", got, err)
	}
	if tip, err := c.Reword(t.Context(), "", "", nil); tip != testrepo.Tip(t, dir, "HEAD") || err != nil {
		t.Errorf("its last commit is %s (%v)", tip, err)
	}
	if commit, err := c.Deliver(t.Context()); commit != "" || err != nil {
		t.Errorf("its folder has got %q (%v)", commit, err)
	}
}

func TestCopy_Conflicts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	f := fits(t)
	commit(t, f.dir, "b.txt", "b\n")
	work := commit(t, f.dir, "a.txt", "mine\n")
	with := commit(t, f.folder, "a.txt", "theirs\n")
	must(t, f.c.Refresh(ctx, ofTask))
	conflict := store.LandingConflict{Folder: f.folder, Work: work, With: with, Files: []string{"a.txt"}}
	if done, marked, err := f.c.Resolved(ctx, conflict); done || marked != nil || err != nil {
		t.Errorf("it is resolved before anybody has begun: %v, %q (%v)", done, marked, err)
	}
	// The agent puts its work there, leaves a marker of git and changes another file.
	git(t, f.dir, "reset", "-q", "--hard", with)
	commit(t, f.dir, "work.txt", "work\n")
	commit(t, f.dir, "b.txt", "changed as well\n")
	commit(t, f.dir, "a.txt", "<<<<<<< HEAD\ntheirs\n=======\nmine\n>>>>>>> "+work[:8]+" (a.txt)\n")
	if done, marked, err := f.c.Resolved(ctx, conflict); !done || !slices.Equal(marked, []string{"a.txt"}) || err != nil {
		t.Errorf("it is resolved: %v, with markers in %q (%v)", done, marked, err)
	}
	if marked, err := f.c.Marked(ctx, with); !slices.Equal(marked, []string{"a.txt"}) || err != nil {
		t.Errorf("there are markers in %q (%v)", marked, err)
	}
	if more, err := f.c.Besides(ctx, conflict); !slices.Equal(more, []string{"b.txt"}) || err != nil {
		t.Errorf("besides the conflict %q was changed (%v)", more, err)
	}
	gone := conflict
	gone.Work = "gone"
	if done, _, err := f.c.Resolved(ctx, gone); done || err == nil {
		t.Error("a conflict with a commit that is gone is resolved")
	}
	if more, err := f.c.Besides(ctx, gone); len(more) > 0 || err == nil {
		t.Errorf("besides a conflict with a commit that is gone there is %q", more)
	}
}

func TestCopy_Undo(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	first := testrepo.Tip(t, folder, "HEAD")
	second := commit(t, folder, "a.txt", "b\n")
	third := commit(t, folder, "c.txt", "c\n")
	last := commit(t, folder, "a.txt", "built on it\n")
	here := computerWith(t)
	dir := makeCopies(t, here, "t1", folder)[folder]
	c := here.Copy(folder, dir)
	of := func(from, to string) place.Undoing { return place.Undoing{From: from, To: to, Message: "undo " + to} }

	did, err := c.Undo(ctx, []place.Undoing{of(second, third), of(first, second)})
	conflict, ok := errors.AsType[*place.Conflict](err)
	if did || !ok || !slices.Equal(conflict.Files, []string{"a.txt"}) || testrepo.Tip(t, dir, "HEAD") != last || !exists(filepath.Join(dir, "c.txt")) {
		t.Errorf("with a commit on top of it: %v (%v)", did, err)
	}
	if did, err := c.Undo(ctx, []place.Undoing{of(third, last), of(second, third)}); !did || err != nil || exists(filepath.Join(dir, "c.txt")) || read(t, filepath.Join(dir, "a.txt")) != "b\n" {
		t.Errorf("nothing was undone: %v (%v)", did, err)
	}
	if got := git(t, dir, "log", "-2", "--format=%s"); got != "undo "+third+"\nundo "+last {
		t.Errorf("the commits are %q", got)
	}
	if did, err := c.Undo(ctx, []place.Undoing{of(second, third)}); did || err != nil {
		t.Errorf("it was undone twice: %v (%v)", did, err)
	}
	if did, err := c.Undo(ctx, []place.Undoing{of("gone", third)}); did || err == nil {
		t.Errorf("a commit that is gone was undone: %v", did)
	}
	must(t, os.Remove(filepath.Join(dir, ".git")))
	must(t, os.RemoveAll(repositoryOf(dir)))
	if did, err := c.Undo(ctx, nil); did || err == nil {
		t.Errorf("something was undone in a copy without a repository: %v", did)
	}
}
