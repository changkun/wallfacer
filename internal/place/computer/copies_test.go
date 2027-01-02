// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

var ofTask = place.Origin{Branch: "task/x"}

// repositoryOf returns where the repository of a working copy is.
func repositoryOf(dir string) string {
	return filepath.Join(filepath.Dir(dir), ".repositories", filepath.Base(dir)+".git")
}

// oneCopy returns the place of a copy of a folder in which the task has committed work.txt and has
// more in new.txt, and its path.
func oneCopy(t *testing.T, here place.Place, folder string) (c place.Copy, dir string) {
	t.Helper()
	dir = makeCopies(t, here, "t1", folder)[folder]
	commit(t, dir, "work.txt", "work")
	write(t, dir, "new.txt", "new")
	return here.Copy(folder, dir), dir
}

func stands(t *testing.T, c place.Copy, want place.Standing) {
	t.Helper()
	if got := c.Stands(t.Context()); got != want {
		t.Errorf("the copy stands at %d, want %d", got, want)
	}
}

func TestCopy_Make(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "first"), t.TempDir()
	first := testrepo.Tip(t, repo, "HEAD")
	commit(t, repo, "a.txt", "second")
	write(t, plain, "b.txt", "b")
	other := t.TempDir()
	write(t, other, "b.txt", "of another copy")
	for name, c := range map[string]struct {
		owner          string
		folder, commit string
		of             place.Origin
		file, has      string
		target         string
	}{
		"what is checked out":      {"t1", repo, "", ofTask, "a.txt", "second", "main"},
		"a commit":                 {"t2", repo, first, place.Origin{Branch: "task/x", Target: "release"}, "a.txt", "first", "release"},
		"a folder":                 {"t3", plain, "", ofTask, "b.txt", "b", ""},
		"another copy of a folder": {"t4", plain, "", place.Origin{Branch: "task/x", From: other}, "b.txt", "of another copy", ""},
		// The folder got its history after that copy was made.
		"another copy, which is plain": {"t5", repo, "", place.Origin{Branch: "task/x", From: other}, "b.txt", "of another copy", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			planned, err := here.Plan(c.owner, []string{c.folder})
			must(t, err)
			copied := here.Copy(c.folder, planned[c.folder])
			stands(t, copied, place.Missing)
			target, err := copied.Make(t.Context(), c.of, c.commit)
			if err != nil || target != c.target {
				t.Fatalf("the work goes back onto %q (%v), want %q", target, err, c.target)
			}
			stands(t, copied, place.InOrder)
			if got := read(t, filepath.Join(planned[c.folder], c.file)); got != c.has {
				t.Errorf("%s has %q, want %q", c.file, got, c.has)
			}
			if copied.Plain() != (c.file == "b.txt") {
				t.Errorf("the copy is plain: %v", copied.Plain())
			}
			must(t, copied.Open(t.Context(), c.of)) // nothing to do
		})
	}
}

// The commits of a branch that are to go elsewhere are the work of a copy that is made at the last of
// them, also when the branch has them no more.
func TestCopy_Make_WithWorkInIt(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	first := testrepo.Tip(t, repo, "HEAD")
	last := commit(t, repo, "b.txt", "b")
	planned, err := here.Plan("t1", []string{repo})
	must(t, err)
	copied := here.Copy(repo, planned[repo])
	_, err = copied.Make(t.Context(), place.Origin{Branch: "task/x", Target: "main", Begins: first}, last)
	must(t, err)
	git(t, repo, "reset", "-q", "--hard", first)
	task := &store.Task{WorktreePaths: planned, Targets: map[string]string{repo: "main"}}
	if at, err := here.Work(task).Begins(t.Context(), repo); at != first || err != nil {
		t.Errorf("the work begins at %q (%v), want %q", at, err, first)
	}
	_, err = here.Copy(repo, filepath.Join(here.Room("t2"), "app")).Make(t.Context(), place.Origin{Branch: "task/x", Begins: "gone"}, last)
	if err == nil || exists(here.Room("t2")) {
		t.Errorf("the work begins at a commit that is not there (%v), and there is a room: %v", err, exists(here.Room("t2")))
	}
}

// What was begun of a copy that cannot be made goes again, and what else is in the room stays.
func TestCopy_MakeFails(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	write(t, plain, "b.txt", "b")
	_, err := here.Copy(repo, filepath.Join(here.Room("t1"), "app")).Make(t.Context(), ofTask, strings.Repeat("1", 40))
	if err == nil || exists(here.Room("t1")) {
		t.Errorf("the work begins at a commit that is nowhere (%v), and there is a room: %v", err, exists(here.Room("t1")))
	}
	gone := place.Origin{Branch: "task/x", From: filepath.Join(plain, "gone")}
	_, err = here.Copy(plain, filepath.Join(here.Room("t1"), "app")).Make(t.Context(), gone, "")
	if err == nil || !strings.HasPrefix(err.Error(), "copy "+plain+": ") || exists(here.Room("t1")) {
		t.Errorf("the error is %v, and there is a room: %v", err, exists(here.Room("t1")))
	}
	copies := makeCopies(t, here, "t2", plain)
	if _, err = here.Copy(repo, filepath.Join(here.Room("t2"), "app")).Make(t.Context(), ofTask, strings.Repeat("1", 40)); err == nil {
		t.Error("the work begins at a commit that is nowhere")
	}
	stands(t, here.Copy(plain, copies[plain]), place.InOrder)
}

// However a copy was damaged, opening it has the files there with what was not committed.
func TestCopy_Open(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		damage func(t *testing.T, here place.Place, folder, dir string)
		stood  place.Standing
		commit bool // the work is still a commit afterwards
	}{
		"put away": {func(t *testing.T, here place.Place, folder, dir string) {
			_, err := here.Work(&store.Task{WorktreePaths: map[string]string{folder: dir}}).PutAway(t.Context())
			must(t, err)
		}, place.Away, true},
		"without its link": {func(t *testing.T, _ place.Place, _, dir string) { must(t, os.Remove(filepath.Join(dir, ".git"))) }, place.Damaged, true},
		"with a repository that an agent has made": {func(t *testing.T, _ place.Place, _, dir string) {
			must(t, os.Remove(filepath.Join(dir, ".git")))
			git(t, dir, "init", "-q")
		}, place.Damaged, true},
		"without its repository": {func(t *testing.T, _ place.Place, _, dir string) {
			must(t, os.RemoveAll(repositoryOf(dir)))
		}, place.Damaged, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			here, _ := rooms(t)
			repo := testrepo.New(t, "a.txt", "a")
			copied, dir := oneCopy(t, here, repo)
			c.damage(t, here, repo, dir)
			stands(t, copied, c.stood)
			must(t, copied.Open(t.Context(), ofTask))
			stands(t, copied, place.InOrder)
			if work, added := read(t, filepath.Join(dir, "work.txt")), read(t, filepath.Join(dir, "new.txt")); work != "work" || added != "new" {
				t.Errorf("the files have %q and %q", work, added)
			}
			if got := git(t, dir, "log", "-1", "--format=%s"); (got == "work.txt") != c.commit {
				t.Errorf("the last commit is %q", got)
			}
		})
	}
}

func TestCopy_OpenWhereNothingIsLeft(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo, plain := testrepo.New(t, "a.txt", "a"), t.TempDir()
	for _, folder := range []string{repo, plain} {
		copied := here.Copy(folder, filepath.Join(here.Room("t1"), "app"))
		if err := copied.Open(t.Context(), ofTask); !errors.Is(err, place.ErrLost) || err.Error() != "the working copy is gone" {
			t.Errorf("the error for %s is %v", folder, err)
		}
	}
	if err := here.Copy(repo, filepath.Join(here.Room("t1"), "app")).Refresh(t.Context(), ofTask); !errors.Is(err, place.ErrLost) {
		t.Errorf("a copy that is gone is refreshed: %v", err)
	}
}

// The copy of a folder without git gets a history again that begins with what it was made from.
func TestCopy_OpenAPlainOne(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	plain := t.TempDir()
	write(t, plain, "a.txt", "a")
	copied, dir := oneCopy(t, here, plain)
	must(t, os.RemoveAll(filepath.Join(dir, ".git")))
	stands(t, copied, place.Damaged)
	gone := place.Origin{Branch: "task/x", From: filepath.Join(plain, "gone")}
	if err := copied.Open(t.Context(), gone); err == nil || !strings.Contains(err.Error(), "its files are in "+dir) {
		t.Errorf("the error is %v", err)
	}
	must(t, copied.Open(t.Context(), ofTask))
	if got := git(t, dir, "status", "--porcelain"); got != "?? new.txt\n?? work.txt" {
		t.Errorf("the changes are %q", got)
	}
	must(t, copied.Refresh(t.Context(), ofTask))
	must(t, copied.Resume(t.Context())) // which does nothing
	must(t, copied.TakeOver(t.Context(), ofTask))
}

func TestCopy_Refresh(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	copied, dir := oneCopy(t, here, repo)
	later := commit(t, repo, "b.txt", "b")
	lock := filepath.Join(repositoryOf(dir), "index.lock")
	must(t, os.WriteFile(lock, nil, 0o600))
	must(t, copied.Refresh(t.Context(), ofTask))
	if got := testrepo.Tip(t, dir, "main"); got != later || exists(lock) {
		t.Errorf("main is at %s, want %s, and the lock is there: %v", got, later, exists(lock))
	}
	if got := read(t, filepath.Join(dir, "new.txt")); got != "new" {
		t.Errorf("new.txt has %q", got)
	}
}

// A server that has stopped in the middle of a sync has set aside what was not committed.
func TestCopy_Resume(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	copied, dir := oneCopy(t, here, repo)
	must(t, gitbranch.Park(t.Context(), dir))
	must(t, os.WriteFile(filepath.Join(repositoryOf(dir), "HEAD.lock"), nil, 0o600))
	must(t, copied.Resume(t.Context()))
	if subject, status := git(t, dir, "log", "-1", "--format=%s"), git(t, dir, "status", "--porcelain"); subject != "work.txt" || status != "?? new.txt" {
		t.Errorf("the last commit is %q and the changes are %q", subject, status)
	}
	must(t, here.Copy(repo, filepath.Join(here.Room("t2"), "app")).Resume(t.Context())) // nothing is there
}

// An earlier version had the work in a worktree of the repository of the person.
func TestCopy_TakeOver(t *testing.T) {
	t.Parallel()
	for name, take := range map[string]func(*testing.T, place.Copy, place.Origin) error{
		"at the start":      func(t *testing.T, c place.Copy, of place.Origin) error { return c.TakeOver(t.Context(), of) },
		"when it is opened": func(t *testing.T, c place.Copy, of place.Origin) error { return c.Open(t.Context(), of) },
		"when it is used":   func(t *testing.T, c place.Copy, of place.Origin) error { return c.Refresh(t.Context(), of) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			here, _ := rooms(t)
			repo := testrepo.New(t, "a.txt", "a")
			for owner, target := range map[string]string{"t1": "", "t2": "main", "t3": "gone"} {
				dir, of := filepath.Join(here.Room(owner), "app"), place.Origin{Branch: "task/" + owner, Target: target}
				git(t, repo, "worktree", "add", "-q", "-b", of.Branch, dir)
				commit(t, dir, "work.txt", "work")
				write(t, dir, "new.txt", "new")
				copied := here.Copy(repo, dir)
				stands(t, copied, place.InOrder)
				must(t, take(t, copied, of))
				if got := git(t, repo, "branch", "--list", of.Branch); got != "" || !exists(repositoryOf(dir)) {
					t.Errorf("with the target %q the repository has the branch %q", target, got)
				}
				if got := read(t, filepath.Join(dir, "new.txt")); got != "new" {
					t.Errorf("new.txt has %q", got)
				}
			}
		})
	}
	here, _ := rooms(t)
	none := here.Copy(testrepo.New(t, "a.txt", "a"), filepath.Join(here.Room("t1"), "app"))
	for _, of := range []place.Origin{ofTask, {}} {
		if err := none.TakeOver(t.Context(), of); err != nil {
			t.Errorf("where nothing is the error is %v", err)
		}
	}
}

func TestCopy_Drop(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	one, two := testrepo.New(t, "a.txt", "a"), testrepo.New(t, "a.txt", "a")
	copies := makeCopies(t, here, "t1", one, two)
	must(t, here.Copy(one, copies[one]).Drop(t.Context(), "task/x"))
	stands(t, here.Copy(one, copies[one]), place.Missing)
	stands(t, here.Copy(two, copies[two]), place.InOrder)
	if refs := git(t, one, "for-each-ref", "refs/wallfacer"); refs != "" {
		t.Errorf("the repository still has %s", refs)
	}
	must(t, here.Copy(two, copies[two]).Drop(t.Context(), "task/x"))
	if exists(here.Room("t1")) {
		t.Error("the empty room is still there")
	}
}

func TestCopy_Deliver(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	copied, dir := oneCopy(t, here, repo)
	tip, err := copied.Deliver(t.Context())
	if err != nil || tip != testrepo.Tip(t, dir, "HEAD") {
		t.Fatalf("the last commit is %s (%v)", tip, err)
	}
	next := filepath.Join(here.Room("t2"), "app")
	_, err = here.Copy(repo, next).Make(t.Context(), ofTask, tip)
	must(t, err)
	if got := read(t, filepath.Join(next, "work.txt")); got != "work" {
		t.Errorf("the next copy has %q", got)
	}
}

func TestCopy_Whole(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	copied, dir := oneCopy(t, here, repo)
	must(t, copied.Whole(t.Context()))
	git(t, dir, "init", "-q", "tool")
	write(t, dir, "tool/a.go", "a")
	err := copied.Whole(t.Context())
	nested, ok := errors.AsType[*place.Nested](err)
	if !ok || nested.Folder != repo || !slices.Equal(nested.Inside, []string{"tool/"}) || err.Error() != filepath.Base(repo)+" has repositories of their own inside: tool/" {
		t.Errorf("the error is %v", err)
	}
	must(t, os.WriteFile(filepath.Join(repositoryOf(dir), "MERGE_HEAD"), []byte(testrepo.Tip(t, dir, "HEAD")+"\n"), 0o600))
	err = copied.Whole(t.Context())
	half, ok := errors.AsType[*place.Unfinished](err)
	if !ok || half.Folder != repo || half.Command != "merge" || err.Error() != "git merge is not finished in "+filepath.Base(repo) {
		t.Errorf("the error is %v", err)
	}
	if err := here.Copy(repo, t.TempDir()).Whole(t.Context()); err == nil {
		t.Error("a folder that git does not know is whole")
	}
}

func TestWork_CopyWith(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	repo := testrepo.New(t, "a.txt", "a")
	docs := filepath.Join(repo, "docs")
	write(t, docs, "a.md", "a")
	work := here.Work(&store.Task{WorktreePaths: map[string]string{repo: "/copies/app"}})
	for folder, want := range map[string]string{repo: "/copies/app", docs: "/copies/app", t.TempDir(): ""} {
		if got := work.CopyWith(folder); got != want {
			t.Errorf("the copy with %s is %q, want %q", folder, got, want)
		}
	}
}

func TestWork_PutAway(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	one, two := testrepo.New(t, ".gitignore", ".env\n"), testrepo.New(t, "a.txt", "a")
	task := &store.Task{WorktreePaths: makeCopies(t, here, "t1", one, two)}
	work, dir := here.Work(task), task.WorktreePaths[one]
	write(t, dir, "new.txt", "new")
	if only, err := work.OnlyHere(t.Context()); err != nil || len(only) > 0 {
		t.Errorf("only here are %v (%v)", only, err)
	}
	write(t, dir, ".env", "KEY=1")
	only, err := work.OnlyHere(t.Context())
	if err != nil || !maps.EqualFunc(only, map[string][]string{one: {".env"}}, slices.Equal) {
		t.Errorf("only here are %v (%v), want .env", only, err)
	}
	// One that cannot go keeps the other.
	git(t, task.WorktreePaths[two], "init", "-q", "tool")
	if left, err := work.PutAway(t.Context()); left != "" || err == nil || !work.CanGo() {
		t.Errorf("%q is left, and the files could go: %v (%v)", left, work.CanGo(), err)
	}
	must(t, os.RemoveAll(filepath.Join(task.WorktreePaths[two], "tool")))
	left, err := work.PutAway(t.Context())
	if err != nil || left == "" || work.CanGo() || exists(dir) {
		t.Fatalf("%q is left, and the files are there: %v (%v)", left, exists(dir), err)
	}
	must(t, here.Delete(t.Context(), left))
	stands(t, here.Copy(one, dir), place.Away)
	if left, err := work.PutAway(t.Context()); left != "" || err != nil {
		t.Errorf("a second time %q is left (%v)", left, err)
	}
	must(t, here.Copy(one, dir).Open(t.Context(), ofTask))
	if got := read(t, filepath.Join(dir, "new.txt")); got != "new" || exists(filepath.Join(dir, ".env")) {
		t.Errorf("new.txt has %q, and .env is back: %v", got, exists(filepath.Join(dir, ".env")))
	}
}

// The files of a folder without git, and those of a copy whose folder has lost its repository, could
// not be written again.
func TestWork_ThatStays(t *testing.T) {
	t.Parallel()
	here, _ := rooms(t)
	plain, gone := t.TempDir(), testrepo.New(t, "a.txt", "a")
	write(t, plain, "a.txt", "a")
	for owner, folder := range map[string]string{"t1": plain, "t2": gone} {
		task := &store.Task{WorktreePaths: makeCopies(t, here, owner, folder)}
		must(t, os.RemoveAll(filepath.Join(gone, ".git")))
		if left, err := here.Work(task).PutAway(t.Context()); left != "" || !errors.Is(err, place.ErrFilesOnlyHere) || err.Error() != "the files of the task are nowhere else" {
			t.Errorf("%q is left of %s (%v)", left, folder, err)
		}
	}
	task := &store.Task{WorktreePaths: map[string]string{plain: filepath.Join(here.Room("t1"), filepath.Base(plain))}}
	if _, err := here.Work(task).OnlyHere(t.Context()); !errors.Is(err, place.ErrFilesOnlyHere) || here.Work(task).CanGo() {
		t.Errorf("the files of a plain copy can go: %v (%v)", here.Work(task).CanGo(), err)
	}
}

// Each of these is the only place where something of the work is.
func TestWork_Unsaved(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plain  bool
		change func(t *testing.T, here place.Place, folder string, task *store.Task, dir string)
		says   string // %f is the folder, %d the copy and %h its last commit; empty when all is saved
	}{
		"nothing was done": {change: func(*testing.T, place.Place, string, *store.Task, string) {}},
		"a change": {change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			write(t, dir, "new.txt", "new")
		},
			says: "the worktree of %f has uncommitted changes"},
		"a commit": {change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			commit(t, dir, "new.txt", "new")
		},
			says: "no branch of %f has the commit %h"},
		"a commit that was delivered": {change: func(t *testing.T, here place.Place, folder string, _ *store.Task, dir string) {
			commit(t, dir, "new.txt", "new")
			_, err := here.Copy(folder, dir).Deliver(t.Context())
			must(t, err)
		}, says: "no branch of %f has the commit %h"},
		"a commit that a branch has": {change: func(t *testing.T, here place.Place, folder string, _ *store.Task, dir string) {
			commit(t, dir, "new.txt", "new")
			tip, err := here.Copy(folder, dir).Deliver(t.Context())
			must(t, err)
			git(t, folder, "branch", "landed", tip)
		}},
		"a change that was put away": {change: func(t *testing.T, here place.Place, _ string, task *store.Task, dir string) {
			write(t, dir, "new.txt", "new")
			_, err := here.Work(task).PutAway(t.Context())
			must(t, err)
		}, says: "no branch of %f has the commit "},
		"files without their repository": {change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			must(t, os.Remove(filepath.Join(dir, ".git")))
		}, says: "the worktree of %f is no longer linked to its repository: %d"},
		"files of an earlier version": {change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			must(t, os.RemoveAll(repositoryOf(dir)))
		}, says: "the worktree of %f is of an earlier version and could not be taken over"},
		"a copy at another path": {change: func(_ *testing.T, _ place.Place, folder string, task *store.Task, dir string) {
			task.WorktreePaths[folder] = filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(dir))), "moved", filepath.Base(dir))
		}, says: "the working copy of %f is not at "},
		"no copy any more": {change: func(t *testing.T, here place.Place, _ string, task *store.Task, _ string) {
			_, err := here.Close(t.Context(), task.ID.String(), task.WorktreePaths, "task/x")
			must(t, err)
		}},
		"what was copied back": {plain: true, change: func(t *testing.T, _ place.Place, folder string, task *store.Task, dir string) {
			task.CommitHashes = map[string]string{folder: commit(t, dir, "new.txt", "new")}
		}},
		"what was not copied back": {plain: true, change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			commit(t, dir, "new.txt", "new")
		},
			says: "the changes to the copy of %f were not copied back"},
		"a change in the copy of a folder": {plain: true, change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			write(t, dir, "new.txt", "new")
		},
			says: "the worktree of %f has uncommitted changes"},
		"the copy of a folder without a commit": {plain: true, change: func(t *testing.T, _ place.Place, _ string, _ *store.Task, dir string) {
			must(t, os.RemoveAll(filepath.Join(dir, ".git")))
			git(t, dir, "init", "-q")
			write(t, dir, ".git/info/exclude", "*")
		}, says: "read the commit of the copy of %f: it has none"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			here, _ := rooms(t)
			folder := testrepo.New(t, "a.txt", "a")
			if c.plain {
				folder = t.TempDir()
				write(t, folder, "a.txt", "a")
			}
			task := &store.Task{ID: uuid.New()}
			task.WorktreePaths = makeCopies(t, here, task.ID.String(), folder)
			dir := task.WorktreePaths[folder]
			c.change(t, here, folder, task, dir)
			head := ""
			if strings.Contains(c.says, "%h") {
				head = testrepo.Tip(t, dir, "HEAD")
			}
			says := strings.NewReplacer("%f", folder, "%d", dir, "%h", head).Replace(c.says)
			err := here.Work(task).Unsaved(t.Context())
			if says == "" && err != nil || says != "" && (err == nil || !strings.HasPrefix(err.Error(), says)) {
				t.Errorf("the error is %v, want %q", err, says)
			}
		})
	}
}

// A server that was stopped while it wrote the files of a copy leaves a part of them. They are not the
// work: the repository beside them has all of it.
func TestWork_PutAwayWhatWasNotWrittenWhole(t *testing.T) {
	t.Parallel()
	for name, left := range map[string]map[string]string{
		"only the folder": {},
		"some files":      {".git": "gitdir: ", "a.txt": "a"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			here, _ := rooms(t)
			repo := testrepo.New(t, "a.txt", "a")
			work, _, dir := workIn(t, here, repo)
			_, err := work.PutAway(t.Context())
			must(t, err)
			write(t, repositoryOf(dir), "wallfacer-unfinished", "")
			must(t, os.Remove(filepath.Join(repositoryOf(dir), "index")))
			must(t, os.MkdirAll(dir, 0o755))
			for file, content := range left {
				if file == ".git" {
					content += filepath.ToSlash(repositoryOf(dir)) + "\n"
				}
				write(t, dir, file, content)
			}
			stands(t, here.Copy(repo, dir), place.Away)
			if only, err := work.OnlyHere(t.Context()); len(only) > 0 || err != nil {
				t.Errorf("only here are %v (%v)", only, err)
			}
			if aside, err := work.PutAway(t.Context()); aside == "" || err != nil || exists(dir) {
				t.Errorf("%q is left, and the files are there: %v (%v)", aside, exists(dir), err)
			}
			must(t, here.Copy(repo, dir).Open(t.Context(), ofTask))
			if status := git(t, dir, "status", "--porcelain"); status != "?? new.txt" || read(t, filepath.Join(dir, "new.txt")) != "new" {
				t.Errorf("the changes are %q, want what was not committed", status)
			}
		})
	}
}
