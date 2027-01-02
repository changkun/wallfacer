// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch_test

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// git runs git in a folder and returns what it prints.
var git = testrepo.Git

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// commit writes a file and commits it on what is checked out in dir.
func commit(t *testing.T, dir, name, content string) string {
	t.Helper()
	write(t, dir, name, content)
	git(t, dir, "add", "-f", name)
	git(t, dir, "commit", "-q", "-m", "change "+name)
	return git(t, dir, "rev-parse", "HEAD")
}

// withWork returns a repository on main and a working copy of the branch work.
func withWork(t *testing.T) (repo, worktree string) {
	t.Helper()
	repo, worktree = testrepo.New(t, "a.txt", "one\ntwo\nthree\n"), filepath.Join(t.TempDir(), "work")
	git(t, repo, "worktree", "add", "-q", "-b", "work", worktree)
	return repo, worktree
}

// sameFolder reports whether two paths lead to one folder. Git follows links and
// writes slashes, so its path can differ from that of the test.
func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()
	one, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(one, other)
}

// everything returns the content of every file in a folder, the index and the
// stash, so that a change of any of them shows.
func everything(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{
		" staged": git(t, dir, "diff", "--cached"),
		" stash":  git(t, dir, "stash", "list"),
		" branch": git(t, dir, "branch", "--show-current"),
	}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.Name() == ".git" && d.IsDir():
			return filepath.SkipDir
		case d.Type().IsRegular() && d.Name() != ".git":
			rel, _ := filepath.Rel(dir, path)
			all[rel] = read(t, dir, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestRebase(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, work, "mine.txt", "mine")
	onto := commit(t, repo, "theirs.txt", "theirs")
	if err := gitbranch.Rebase(t.Context(), work, onto, onto); err != nil {
		t.Fatal(err)
	}
	if got := git(t, work, "log", "--format=%s", "-3"); got != "change mine.txt\nchange theirs.txt\ninit" {
		t.Errorf("the history is\n%s", got)
	}
}

// What is not committed moves along with a rebase, and is not committed after it.
func TestParkAndUnpark(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, work, "mine.txt", "mine")
	onto := commit(t, repo, "theirs.txt", "theirs")
	refuse := filepath.Join(repo, ".git", "hooks", "pre-commit")
	write(t, repo, ".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(refuse, 0o755); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time there is nothing to put away
		if err := gitbranch.Park(t.Context(), work); err != nil {
			t.Fatal(err)
		}
	}
	if err := gitbranch.Unpark(t.Context(), work); err != nil {
		t.Fatal(err)
	}
	if got := git(t, work, "log", "-1", "--format=%s"); got != "change mine.txt" {
		t.Errorf("the last commit is %q, want the one that was there", got)
	}

	write(t, work, "a.txt", "changed\n")
	write(t, work, "mine.txt", "staged")
	git(t, work, "add", "mine.txt")
	write(t, work, "new/file.txt", "new")
	if err := gitbranch.Park(t.Context(), work); err != nil {
		t.Fatal(err)
	}
	if left := git(t, work, "status", "--porcelain"); left != "" {
		t.Errorf("%q is not put away", left)
	}
	if err := gitbranch.Rebase(t.Context(), work, onto, onto); err != nil {
		t.Fatal(err)
	}
	for range 2 { // again, as after a server that was stopped right after it
		if err := gitbranch.Unpark(t.Context(), work); err != nil {
			t.Fatal(err)
		}
	}
	if got := git(t, work, "log", "--format=%s", "-3"); got != "change mine.txt\nchange theirs.txt\ninit" {
		t.Errorf("the history is\n%s", got)
	}
	if read(t, work, "a.txt") != "changed\n" || read(t, work, "mine.txt") != "staged" || read(t, work, "new/file.txt") != "new" {
		t.Error("a change is lost")
	}
	if got := git(t, work, "status", "--porcelain"); got != "M a.txt\n M mine.txt\n?? new/" {
		t.Errorf("the status is\n%s", got)
	}
}

// A server can be stopped while a rebase moves what is not committed. One that an
// agent has begun is not touched.
func TestUnpark_InAnUnfinishedRebase(t *testing.T) {
	t.Parallel()
	for _, ours := range []bool{true, false} {
		repo, work := withWork(t)
		before := commit(t, work, "a.txt", "mine\n")
		commit(t, repo, "a.txt", "theirs\n")
		if ours {
			write(t, work, "b.txt", "not committed")
			if err := gitbranch.Park(t.Context(), work); err != nil {
				t.Fatal(err)
			}
		}
		if err := exec.CommandContext(t.Context(), "git", "-C", work, "rebase", "main").Run(); err == nil {
			t.Fatal("no conflict")
		}
		if err := gitbranch.Unpark(t.Context(), work); err != nil {
			t.Fatal(err)
		}
		command, err := gitbranch.Unfinished(t.Context(), work)
		if err != nil {
			t.Fatal(err)
		}
		if !ours {
			if command != "rebase" {
				t.Error("the rebase of the agent is gone")
			}
			continue
		}
		if command != "" || git(t, work, "rev-parse", "HEAD") != before || git(t, work, "status", "--porcelain") != "?? b.txt" {
			t.Errorf("there is %q unfinished at %s with %q", command, git(t, work, "log", "-1", "--format=%s"), git(t, work, "status", "--porcelain"))
		}
	}
}

// Somebody has taken a commit out of the branch that the work was begun from. It is not work.
func TestRebase_LeavesOutWhatWasTakenOutOfTheBranch(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	first := git(t, repo, "rev-parse", "main")
	write(t, repo, "wrong.txt", "wrong")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "Wrong")
	wrong := git(t, repo, "rev-parse", "main")
	git(t, work, "reset", "-q", "--hard", wrong)
	write(t, work, "work.txt", "work")
	git(t, work, "add", "-A")
	git(t, work, "commit", "-q", "-m", "The work")
	git(t, repo, "reset", "-q", "--hard", first)

	if err := gitbranch.Rebase(t.Context(), work, first, wrong); err != nil {
		t.Fatal(err)
	}
	if got := git(t, work, "log", "--format=%s", first+"..HEAD"); got != "The work" {
		t.Errorf("the branch has %q, want only the work", got)
	}
}

func TestRebase_Conflict(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	before := commit(t, work, "a.txt", "mine\n")
	onto := commit(t, repo, "a.txt", "theirs\n")
	err := gitbranch.Rebase(t.Context(), work, onto, onto)
	conflict, ok := errors.AsType[*gitbranch.Conflict](err)
	if !ok || !slices.Equal(conflict.Files, []string{"a.txt"}) {
		t.Fatalf("err = %#v", err)
	}
	if got := git(t, work, "rev-parse", "HEAD"); got != before || git(t, work, "status", "--porcelain") != "" || git(t, work, "branch", "--show-current") != "work" {
		t.Errorf("the working copy is not as it was: %s %q", got, git(t, work, "status"))
	}
}

// An agent, or a server that was stopped, can leave an operation in the middle.
func TestUnfinishedAndAbandon(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"rebase", "merge", "cherry-pick"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			before := commit(t, work, "a.txt", "mine\n")
			commit(t, repo, "a.txt", "theirs\n")
			if got, err := gitbranch.Unfinished(t.Context(), work); got != "" || err != nil {
				t.Errorf("before it there is %q unfinished (%v)", got, err)
			}
			if err := exec.CommandContext(t.Context(), "git", "-C", work, command, "main").Run(); err == nil {
				t.Fatal("no conflict")
			}
			if got, err := gitbranch.Unfinished(t.Context(), work); got != command || err != nil {
				t.Errorf("unfinished is %q (%v), want %q", got, err, command)
			}
			if err := gitbranch.Abandon(t.Context(), work); err != nil {
				t.Fatal(err)
			}
			if git(t, work, "rev-parse", "HEAD") != before || git(t, work, "status", "--porcelain") != "" {
				t.Error("the working copy is not as it was")
			}
		})
	}
}

// Only repositories that a commit would hide are meant: not those that git ignores, and not a
// submodule, whose commit is in the history.
func TestNested(t *testing.T) {
	t.Parallel()
	_, work := withWork(t)
	write(t, work, ".gitignore", "ignored\n")
	write(t, work, "new/file.txt", "new\n")
	for _, dir := range []string{"ignored", "tool", "deep/er é"} {
		write(t, work, dir+"/x.txt", "x\n")
		git(t, filepath.Join(work, dir), "init", "-q")
	}
	got, err := gitbranch.Nested(t.Context(), work)
	if err != nil || !slices.Equal(got, []string{"deep/er é/", "tool/"}) {
		t.Errorf("inside are %q, %v", got, err)
	}
}

func TestAlone(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "a.txt", "a")
	git(t, repo, "checkout", "-q", "--detach")
	commit(t, repo, "b.txt", "b\n")
	last := commit(t, repo, "c.txt", "c\n")
	want := func(when string, want int) {
		t.Helper()
		if got, err := gitbranch.Alone(t.Context(), repo, last); err != nil || got != want {
			t.Errorf("%s: %d commits are on no branch (%v), want %d", when, got, err, want)
		}
	}
	want("at first", 2)
	git(t, repo, "update-ref", "refs/wallfacer/1/start", last)
	want("with a ref of a copy", 2)
	git(t, repo, "branch", "theirs", "HEAD~1")
	want("with a branch on the first", 1)
	git(t, repo, "update-ref", "refs/remotes/origin/main", last)
	want("pushed", 0)
}

// Who resolved the conflicts in a merge is not asked for them again, and the
// history stays one line.
func TestRebase_WorkWithAMerge(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, work, "b.txt", "mine\n")
	commit(t, work, "a.txt", "mine\n")
	onto := commit(t, repo, "a.txt", "theirs\n")
	if err := exec.CommandContext(t.Context(), "git", "-C", work, "merge", "main").Run(); err == nil {
		t.Fatal("no conflict")
	}
	write(t, work, "a.txt", "both\n")
	git(t, work, "commit", "-qam", "merge main")

	if err := gitbranch.Rebase(t.Context(), work, onto, onto); err != nil {
		t.Fatal(err)
	}
	if got := git(t, work, "log", "--format=%s", onto+"..HEAD"); got != "change a.txt" {
		t.Errorf("on top of the others is %q, want one commit", got)
	}
	if read(t, work, "a.txt") != "both\n" || read(t, work, "b.txt") != "mine\n" || git(t, work, "status", "--porcelain") != "" {
		t.Errorf("the work is not all there: %s", git(t, work, "show", "--stat"))
	}
}

// Work that only merged in what is on the branch by now adds no commit to it.
func TestRebase_NothingButAMerge(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, repo, "b.txt", "other\n")
	git(t, work, "merge", "-q", "--no-ff", "-m", "merge main", "main")
	git(t, work, "commit", "-q", "--amend", "--allow-empty", "--no-edit")
	if git(t, work, "rev-list", "--count", "main..HEAD") == "0" {
		t.Fatal("the work has no merge")
	}
	if err := gitbranch.Rebase(t.Context(), work, git(t, repo, "rev-parse", "main"), "HEAD~1"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, work, "rev-list", "--count", "main..HEAD"); got != "0" {
		t.Errorf("%s commits without a change are left", got)
	}
}

func TestForward(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(t *testing.T, repo string) (folder string){
		"checked out": func(_ *testing.T, repo string) string { return repo },
		"with changes in other files": func(t *testing.T, repo string) string {
			write(t, repo, "a.txt", "changed\n")
			write(t, repo, "new.txt", "new\n")
			write(t, repo, "staged.txt", "staged\n")
			git(t, repo, "add", "staged.txt")
			write(t, repo, "staged.txt", "staged and changed\n")
			return repo
		},
		"another branch is checked out": func(t *testing.T, repo string) string {
			git(t, repo, "switch", "-q", "-c", "other")
			write(t, repo, "mine.txt", "of the person, and not committed\n")
			return ""
		},
		"in another working copy": func(t *testing.T, repo string) string {
			git(t, repo, "switch", "-q", "-c", "other")
			folder := filepath.Join(t.TempDir(), "main")
			git(t, repo, "worktree", "add", "-q", folder, "main")
			return folder
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			tip := commit(t, work, "mine.txt", "mine\n")
			folder := prepare(t, repo)
			want := everything(t, repo)
			if err := gitbranch.CanForward(t.Context(), repo, "main", tip); err != nil {
				t.Errorf("it cannot move: %v", err)
			}
			if err := gitbranch.Forward(t.Context(), repo, "main", tip); err != nil {
				t.Fatal(err)
			}
			if got := git(t, repo, "rev-parse", "main"); got != tip {
				t.Errorf("main is at %s, want %s", got, tip)
			}
			if folder != "" && read(t, folder, "mine.txt") != "mine\n" {
				t.Error("the files did not follow")
			}
			if folder == repo {
				want["mine.txt"] = "mine\n"
			}
			if got := everything(t, repo); !maps.Equal(got, want) {
				t.Errorf("the folder of the person is\n%q, want\n%q", got, want)
			}
			// Again, as after a server that was stopped right after it.
			if err := gitbranch.Forward(t.Context(), repo, "main", tip); err != nil {
				t.Error(err)
			}
		})
	}
}

// What the person has in the same files is not touched, whether git knows the
// file, does not, or was told to look away.
func TestForward_InTheWay(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prepare func(t *testing.T, repo string)
		files   []string
	}{
		"changed": {func(t *testing.T, repo string) { write(t, repo, "a.txt", "of the person\n") }, []string{"a.txt"}},
		"staged": {func(t *testing.T, repo string) {
			write(t, repo, "a.txt", "of the person\n")
			git(t, repo, "add", "a.txt")
		}, []string{"a.txt"}},
		"not added": {func(t *testing.T, repo string) { write(t, repo, "mine.txt", "of the person\n") }, []string{"mine.txt"}},
		"ignored": {func(t *testing.T, repo string) {
			write(t, repo, ".git/info/exclude", "mine.txt\n")
			write(t, repo, "mine.txt", "of the person\n")
		}, []string{"mine.txt"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			commit(t, work, "a.txt", "of the task\n")
			tip := commit(t, work, "mine.txt", "of the task\n")
			tc.prepare(t, repo)
			git(t, repo, "config", "merge.autoStash", "true")
			before, main := everything(t, repo), git(t, repo, "rev-parse", "main")
			for name, move := range map[string]func(context.Context, string, string, string) error{"Forward": gitbranch.Forward, "CanForward": gitbranch.CanForward} {
				err := move(t.Context(), repo, "main", tip)
				blocked, ok := errors.AsType[*gitbranch.InTheWay](err)
				if !ok || !slices.Equal(blocked.Files, tc.files) || !sameFolder(t, blocked.Folder, repo) {
					t.Errorf("%s: %#v, want the files %q", name, err, tc.files)
				}
			}
			if after := everything(t, repo); !maps.Equal(after, before) {
				t.Errorf("the folder of the person is\n%q, was\n%q", after, before)
			}
			if got := git(t, repo, "rev-parse", "main"); got != main {
				t.Error("main has moved")
			}
		})
	}
}

// Git moves the branch itself when the person's rebase ends, so it is not pulled
// away from under it.
func TestForward_InAnUnfinishedRebase(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	git(t, repo, "branch", "topic")
	commit(t, repo, "b.txt", "of main\n")
	git(t, repo, "switch", "-q", "topic")
	commit(t, repo, "b.txt", "of topic\n")
	git(t, repo, "switch", "-q", "main")
	if err := exec.CommandContext(t.Context(), "git", "-C", repo, "rebase", "topic").Run(); err == nil {
		t.Fatal("no conflict")
	}
	git(t, work, "reset", "-q", "--hard", "main")
	tip := commit(t, work, "mine.txt", "mine\n")
	for _, err := range []error{gitbranch.CanForward(t.Context(), repo, "main", tip), gitbranch.Forward(t.Context(), repo, "main", tip)} {
		if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); !ok || !blocked.Busy {
			t.Errorf("err = %#v, want the rebase to be in the way", err)
		}
	}
	git(t, repo, "rebase", "--abort")
}

// Most repositories have their files in one folder. Then git is not asked for the folders, and the
// answer is the same.
func TestCanForward_InTheOnlyFolder(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "one\n")
	start, tip := git(t, repo, "rev-parse", "HEAD"), commit(t, repo, "mine.txt", "mine\n")
	git(t, repo, "switch", "-q", "-c", "other", start)
	git(t, repo, "branch", "-q", "-f", "main", start)
	can := func() error { return gitbranch.CanForward(t.Context(), repo, "main", tip) }
	if err := can(); err != nil {
		t.Errorf("no folder has main, and it cannot move: %v", err)
	}
	t.Run("without git", func(t *testing.T) {
		t.Setenv("PATH", "")
		if err := can(); err != nil {
			t.Errorf("it cannot move: %v", err)
		}
	})

	git(t, repo, "switch", "-q", "main")
	write(t, repo, "mine.txt", "of the person\n")
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](can()); !ok || !slices.Equal(blocked.Files, []string{"mine.txt"}) || !sameFolder(t, blocked.Folder, repo) {
		t.Errorf("%#v is in the way, want the file of the person", blocked)
	}

	git(t, repo, "bisect", "start", "-q", "main", "main")
	git(t, repo, "checkout", "-q", "--detach")
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](can()); !ok || !blocked.Busy {
		t.Errorf("%#v is in the way, want the search with bisect", blocked)
	}
}

func TestForward_BranchThatHasMoved(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	tip := commit(t, work, "mine.txt", "mine\n")
	main := commit(t, repo, "b.txt", "of the person\n")
	for _, err := range []error{gitbranch.CanForward(t.Context(), repo, "main", tip), gitbranch.Forward(t.Context(), repo, "main", tip)} {
		if !errors.Is(err, gitbranch.ErrMoved) {
			t.Errorf("err = %v, want ErrMoved", err)
		}
	}
	if got := git(t, repo, "rev-parse", "main"); got != main {
		t.Error("a commit of the person was left behind")
	}
}

func TestReapply(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	mine := commit(t, repo, "mine.txt", "mine\n")
	onto := commit(t, work, "theirs.txt", "theirs\n")
	write(t, repo, "a.txt", "changed and not committed\n")
	want := everything(t, repo)
	want["theirs.txt"] = "theirs\n"
	if err := gitbranch.Reapply(t.Context(), repo, "main", onto, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "log", "--format=%s", "-3", "main"); got != "change mine.txt\nchange theirs.txt\ninit" {
		t.Errorf("the history is\n%s", got)
	}
	if got := everything(t, repo); !maps.Equal(got, want) {
		t.Errorf("the folder is\n%q, want\n%q", got, want)
	}
	if got := git(t, repo, "rev-parse", "main@{1}"); got != mine {
		t.Error("the commits as they were are not in the log of the branch")
	}
	if got := git(t, repo, "worktree", "list"); strings.Count(got, "\n") != 1 {
		t.Errorf("a working copy is left:\n%s", got)
	}
}

func TestReapply_Conflict(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, repo, "a.txt", "mine\n")
	onto := commit(t, work, "a.txt", "theirs\n")
	before := everything(t, repo)
	err := gitbranch.Reapply(t.Context(), repo, "main", onto, t.TempDir())
	if _, ok := errors.AsType[*gitbranch.Conflict](err); !ok {
		t.Errorf("err = %v, want the conflict", err)
	}
	if after := everything(t, repo); !maps.Equal(after, before) {
		t.Errorf("the folder has changed: %q", after)
	}
}

// TestReplace gives a branch its own work in another form: on top of what others have, and with a
// conflict resolved that git could not. What the branch has got since then follows.
func TestReplace(t *testing.T) {
	t.Parallel()
	for name, later := range map[string]bool{"nothing came since": false, "a commit came since": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			mine := commit(t, repo, "a.txt", "mine\n")
			commit(t, work, "a.txt", "theirs\n")
			resolved := commit(t, work, "a.txt", "both\n")
			want, history := "both\n", "change a.txt\nchange a.txt\ninit"
			if later {
				commit(t, repo, "later.txt", "later\n")
				history = "change later.txt\n" + history
			}
			write(t, repo, "b.txt", "not committed\n")
			tip := git(t, repo, "rev-parse", "main")
			if err := gitbranch.CanReplace(t.Context(), repo, "main", mine, resolved, t.TempDir()); err != nil || git(t, repo, "rev-parse", "main") != tip {
				t.Errorf("the branch cannot move, or has: %v", err)
			}
			if err := gitbranch.Replace(t.Context(), repo, "main", mine, resolved, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			if got := git(t, repo, "log", "--format=%s", "main"); got != history {
				t.Errorf("the history is\n%s\nwant\n%s", got, history)
			}
			if got := everything(t, repo); got["a.txt"] != want || got["b.txt"] != "not committed\n" || later != (got["later.txt"] == "later\n") {
				t.Errorf("the folder is %q", got)
			}
		})
	}
}

// TestReplace_LeavesTheBranch has the branch or the folder in a state in which it cannot move.
func TestReplace_LeavesTheBranch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before func(t *testing.T, repo string)
		branch string
		is     func(error) bool
	}{
		"the commit was taken back": {before: func(t *testing.T, repo string) { git(t, repo, "reset", "-q", "--hard", "HEAD~1") },
			is: func(err error) bool { return errors.Is(err, gitbranch.ErrMoved) }},
		"a later commit conflicts": {before: func(t *testing.T, repo string) { commit(t, repo, "a.txt", "mine, later\n") },
			is: func(err error) bool { _, ok := errors.AsType[*gitbranch.Conflict](err); return ok }},
		"an edit of the same file": {before: func(t *testing.T, repo string) { write(t, repo, "a.txt", "a draft\n") },
			is: func(err error) bool { _, ok := errors.AsType[*gitbranch.InTheWay](err); return ok }},
		"there is no such branch": {branch: "gone",
			is: func(err error) bool { _, ok := errors.AsType[*gitbranch.Gone](err); return ok }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, work := withWork(t)
			mine := commit(t, repo, "a.txt", "mine\n")
			resolved := commit(t, work, "a.txt", "both\n")
			if c.before != nil {
				c.before(t, repo)
			}
			tip, files := git(t, repo, "rev-parse", "main"), everything(t, repo)
			if err := gitbranch.Replace(t.Context(), repo, cmp.Or(c.branch, "main"), mine, resolved, t.TempDir()); !c.is(err) {
				t.Errorf("err = %v", err)
			}
			if err := gitbranch.CanReplace(t.Context(), repo, cmp.Or(c.branch, "main"), mine, resolved, t.TempDir()); !c.is(err) {
				t.Errorf("asked before, err = %v", err)
			}
			if git(t, repo, "rev-parse", "main") != tip || !maps.Equal(everything(t, repo), files) {
				t.Error("the branch or the folder has changed")
			}
		})
	}
}

// TestCanTake says before the work what would be in the way after it.
func TestCanTake(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, repo, "a.txt", "mine\n")
	theirs := commit(t, work, "a.txt", "theirs\n")
	if err := gitbranch.CanTake(t.Context(), repo, "main", theirs); err != nil {
		t.Errorf("err = %v with nothing in the way", err)
	}
	write(t, repo, "a.txt", "a draft\n")
	blocked, ok := errors.AsType[*gitbranch.InTheWay](gitbranch.CanTake(t.Context(), repo, "main", theirs))
	if !ok || !slices.Equal(blocked.Files, []string{"a.txt"}) {
		t.Errorf("in the way is %+v, want a.txt", blocked)
	}
}

// TestBesidesAndMarkers finds what somebody did beyond a conflict, and what they left of it.
func TestBesidesAndMarkers(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, repo, "a.txt", "mine\n")
	mine := commit(t, repo, "with space.txt", "mine\n")
	theirs := commit(t, work, "a.txt", "theirs\n")
	commit(t, work, "a.txt", "both\n")
	now := commit(t, work, "with space.txt", "mine\n")
	check := func(besides, markers string) {
		t.Helper()
		more, err := gitbranch.Besides(t.Context(), work, mine, theirs, now)
		if err != nil || strings.Join(more, ",") != besides {
			t.Errorf("besides the conflict %q was changed (%v), want %q", more, err, besides)
		}
		left, err := gitbranch.Markers(t.Context(), work, now, theirs, mine)
		if err != nil || strings.Join(left, ",") != markers {
			t.Errorf("%q has markers (%v), want %q", left, err, markers)
		}
	}
	check("", "")
	commit(t, work, "title.md", "Title\n=======\n")
	commit(t, work, "a.txt", "<<<<<<< HEAD\nmine\n=======\ntheirs\n>>>>>>> theirs\n")
	now = commit(t, work, "with space.txt", "<<<<<<< HEAD\n")
	check("title.md,with space.txt", "a.txt,with space.txt")
	if left, err := gitbranch.Markers(t.Context(), work, now, theirs, now); err != nil || len(left) != 0 {
		t.Errorf("%q has markers (%v), want none that one of the sides had", left, err)
	}
}

// TestCommitted tells a conflict that was committed as git has written it from a text about one.
func TestCommitted(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, "a.txt", "a\n")
	git(t, dir, "config", "grep.lineNumber", "true") // as some people have it
	base := testrepo.Tip(t, dir, "main")
	here := commit(t, dir, "a.txt", "mine\n")
	conflict := func(names string) string { return "<<<<<<< HEAD\nmine\n=======\ntheirs\n>>>>>>> " + names + "\n" }
	commit(t, dir, "guide.md", conflict("1234567 (add a parser)")+conflict("main")+conflict("topic"))
	commit(t, dir, "rebase [1].md", "Title\n"+conflict(here[:7]+" (change a.txt)"))
	commit(t, dir, "sub/merge.md", conflict(here))
	now := commit(t, dir, "sub/revert.md", conflict("parent of "+here[:9]+" (change a.txt)"))
	got, err := gitbranch.Committed(t.Context(), dir, base, now)
	if want := []string{"rebase [1].md", "sub/merge.md", "sub/revert.md"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the conflicts are in %q (%v), want %q", got, err, want)
	}
	commit(t, dir, "sub/merge.md", "both\n")
	after := commit(t, dir, "rebase [1].md", conflict(here[:7]+" (change a.txt)"))
	if got, err := gitbranch.Committed(t.Context(), dir, now, after); err != nil || len(got) != 0 {
		t.Errorf("what was there before is in %q (%v)", got, err)
	}
}

func TestApartAndSubjects(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	commit(t, repo, "b.txt", "1")
	commit(t, repo, "c.txt", "1")
	commit(t, work, "d.txt", "1")
	a, b, err := gitbranch.Apart(t.Context(), repo, "main", "work")
	if a != 2 || b != 1 || err != nil {
		t.Errorf("apart by %d and %d (%v), want 2 and 1", a, b, err)
	}
	if n, err := gitbranch.Missing(t.Context(), work, "main"); n != 2 || err != nil {
		t.Errorf("%d commits are missing (%v), want 2", n, err)
	}
	fork, err := gitbranch.Fork(t.Context(), work, "HEAD", gitbranch.Local("main"))
	if err != nil {
		t.Fatal(err)
	}
	subjects, err := gitbranch.Subjects(t.Context(), repo, fork, "main", 1)
	if err != nil || len(subjects) != 1 || !strings.HasSuffix(subjects[0], " change c.txt") {
		t.Errorf("subjects = %q (%v), want the newest", subjects, err)
	}
}

func TestUpstream(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "a.txt", "a")
	if got := gitbranch.Upstream(t.Context(), repo, "main"); got != "main" {
		t.Errorf("without a setting it is %q", got)
	}
	git(t, repo, "config", "branch.main.remote", "origin")
	git(t, repo, "config", "branch.main.merge", "refs/heads/trunk")
	if got := gitbranch.Upstream(t.Context(), repo, "main"); got != "trunk" {
		t.Errorf("it is %q, want the one that is set", got)
	}
	for _, set := range [][2]string{
		{"branch.release/1.0+x.merge", "refs/heads/old"}, {"branch.release/1.0+x.merge", "refs/heads/stable"},
		{"branch.release/1.0+x.remote", "origin"}, {"branch.forked.merge", "refs/heads/theirs"}, {"branch.forked.remote", "someone"},
	} {
		git(t, repo, "config", "--add", set[0], set[1])
	}
	for branch, want := range map[string]string{
		"release/1.0+x": "stable", "release/1.0": "release/1.0", "release/100+x": "release/100+x", "forked": "forked",
	} {
		if got := gitbranch.Upstream(t.Context(), repo, branch); got != want {
			t.Errorf("that of %s is %q, want %q", branch, got, want)
		}
	}
}

// It does not matter how the settings are written, and git is asked for them once.
func TestUpstream_WhereItIsWritten(t *testing.T) {
	const followed = "[branch \"main\"]\n\tremote = origin\n\tmerge = refs/heads/trunk\n"
	for name, c := range map[string]struct {
		settings string
		want     string
	}{
		"nowhere":                 {"", "main"},
		"as git does":             {followed, "trunk"},
		"between other branches":  {"[branch \"a\"]\n\tremote = origin\n\tmerge = refs/heads/a\n" + followed + "[branch \"b\"]\n\tmerge = refs/heads/b\n[user]\n\tmerge = refs/heads/c\n", "trunk"},
		"in two parts":            {followed + "[user]\n\tname = A\n[branch \"main\"]\n\tmerge = refs/heads/next\n", "next"},
		"in quotation marks":      {"[branch \"main\"]\n\tremote = \"origin\"\n\tmerge = \"refs/heads/trunk\"\n\tgithub-pr-owner-number = \"a#b#1\"\n", "trunk"},
		"with a mark in it":       {"[branch \"main\"]\n\tremote = origin\n\tmerge = \"refs/heads/tr\\\"unk\"\n", "tr\"unk"},
		"for the remote only":     {"[branch \"main\"]\n\tremote = origin\n", "main"},
		"with other letters":      {"[Branch \"main\"]\n\tRemote = origin\n\tMerge = refs/heads/trunk\n", "trunk"},
		"with a dot":              {"[branch.main]\n\tremote = origin\n\tmerge = refs/heads/trunk\n", "trunk"},
		"in one line":             {"[core] [branch \"main\"] remote = origin\n\tmerge = refs/heads/trunk\n", "trunk"},
		"with spaces":             {"[branch \"main\"]\n    remote = origin\n    merge = refs/heads/trunk\n", "trunk"},
		"with a remark":           {"[branch \"main\"]\n\tremote = origin # ours\n\tmerge = \"refs/heads/trunk\"\n", "trunk"},
		"only in a remark":        {"# [branch \"main\"]\n#\tremote = origin\n#\tmerge = refs/heads/trunk\n", "main"},
		"only in a value":         {"[user]\n\tname = a\\\n[branch \"main\"]\n\tremote = origin\n\tmerge = refs/heads/trunk\n", "main"},
		"with lines of Windows":   {strings.ReplaceAll(followed, "\n", "\r\n"), "trunk"},
		"without an end":          {strings.TrimSuffix(followed, "\n"), "trunk"},
		"in another file":         {"[include]\n\tpath = more\n", "trunk"},
		"with a setting for more": {followed + "\tdescription = the work of a week\n", "trunk"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := testrepo.New(t, "a.txt", "a")
			write(t, repo, ".git/more", followed)
			write(t, repo, ".git/config", read(t, repo, ".git/config")+c.settings)
			if got := gitbranch.Upstream(t.Context(), repo, "main"); got != c.want {
				t.Errorf("it is %q, want %q", got, c.want)
			}
			t.Setenv("PATH", "")
			if got := gitbranch.Upstream(t.Context(), repo, "main"); got != c.want {
				t.Errorf("without git it is %q, want %q", got, c.want)
			}
		})
	}
}

func TestFollowed(t *testing.T) {
	const theirs = "refs/remotes/theirs/main"
	follows := func(t *testing.T, repo, remote, branch string) {
		git(t, repo, "config", "branch.main.remote", remote)
		git(t, repo, "config", "branch.main.merge", branch)
	}
	for name, c := range map[string]struct {
		change func(t *testing.T, repo string)
		want   string
	}{
		"none":             {func(*testing.T, string) {}, ""},
		"one of a remote":  {func(t *testing.T, repo string) { follows(t, repo, "theirs", "refs/heads/main") }, theirs},
		"one that is gone": {func(t *testing.T, repo string) { follows(t, repo, "theirs", "refs/heads/gone") }, ""},
		"one of its own": {func(t *testing.T, repo string) {
			git(t, repo, "branch", "next")
			follows(t, repo, ".", "refs/heads/next")
		}, "refs/heads/next"},
		"one of no remote": {func(t *testing.T, repo string) { follows(t, repo, "nobody", "refs/heads/main") }, ""},
		"no branch": {func(t *testing.T, repo string) {
			follows(t, repo, "theirs", "refs/heads/main")
			git(t, repo, "checkout", "-q", "--detach")
		}, ""},
		"at another place": {func(t *testing.T, repo string) {
			follows(t, repo, "theirs", "refs/heads/main")
			git(t, repo, "config", "remote.theirs.fetch", "+refs/heads/*:refs/far/*")
			git(t, repo, "update-ref", "refs/far/main", "HEAD")
		}, "refs/far/main"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := testrepo.New(t, "a.txt", "a")
			git(t, repo, "remote", "add", "theirs", "https://example.com/a.git")
			git(t, repo, "update-ref", theirs, "HEAD")
			c.change(t, repo)
			ofGit, _ := exec.CommandContext(t.Context(), "git", "-C", repo, "rev-parse", "--symbolic-full-name", "@{upstream}").Output() // it fails when there is none
			if got, err := gitbranch.Followed(t.Context(), repo); err != nil || got != c.want {
				t.Errorf("it follows %q, %v, want %q, and git says %q", got, err, c.want, ofGit)
			}
			if got := strings.TrimSpace(string(ofGit)); got != c.want && !strings.HasPrefix(got, "@") {
				t.Errorf("git says %q, want %q", got, c.want)
			}
		})
	}
	if got, err := gitbranch.Followed(t.Context(), t.TempDir()); err == nil {
		t.Errorf("in no repository a branch follows %q", got)
	}
}

// TestIsMain has a remote whose first branch is known, one from which only branches were fetched,
// and none.
func TestIsMain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		refs [][]string
		want string
	}{
		"no remote":      {want: "main"},
		"main fetched":   {refs: [][]string{{"update-ref", "refs/remotes/origin/main", "main"}, {"update-ref", "refs/remotes/origin/master", "main"}}, want: "main"},
		"master fetched": {refs: [][]string{{"update-ref", "refs/remotes/origin/master", "main"}}, want: "master"},
		"its first one":  {refs: [][]string{{"update-ref", "refs/remotes/origin/main", "main"}, {"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/team/trunk"}}, want: "team/trunk"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := testrepo.New(t, "a.txt", "a")
			for _, args := range tc.refs {
				git(t, repo, args...)
			}
			git(t, repo, "config", "branch.mine.remote", "origin")
			git(t, repo, "config", "branch.mine.merge", "refs/heads/"+tc.want)
			for branch, want := range map[string]bool{tc.want: true, "mine": true, "other": false} {
				if got := gitbranch.IsMain(t.Context(), repo, branch); got != want {
					t.Errorf("%s is the main branch: %t, want %t", branch, got, want)
				}
			}
		})
	}
}

// Whoever asks about a folder that is no repository gets an error with its name,
// and never an answer such as "nothing is missing".
func TestNoRepository(t *testing.T) {
	t.Parallel()
	dir, ctx := t.TempDir(), t.Context()
	for what, ask := range map[string]func() error{
		"Has":        func() error { _, err := gitbranch.Has(ctx, dir, "main", "HEAD"); return err },
		"Apart":      func() error { _, _, err := gitbranch.Apart(ctx, dir, "main", "HEAD"); return err },
		"Fork":       func() error { _, err := gitbranch.Fork(ctx, dir, "HEAD", "main"); return err },
		"Missing":    func() error { _, err := gitbranch.Missing(ctx, dir, "main"); return err },
		"Subjects":   func() error { _, err := gitbranch.Subjects(ctx, dir, "main", "HEAD", 3); return err },
		"Unfinished": func() error { _, err := gitbranch.Unfinished(ctx, dir); return err },
		"Nested":     func() error { _, err := gitbranch.Nested(ctx, dir); return err },
		"Alone":      func() error { _, err := gitbranch.Alone(ctx, dir, "HEAD"); return err },
		"Forward":    func() error { return gitbranch.Forward(ctx, dir, "main", "HEAD") },
		"CanForward": func() error { return gitbranch.CanForward(ctx, dir, "main", "HEAD") },
		"Replace":    func() error { return gitbranch.Replace(ctx, dir, "main", "main", "main", dir) },
		"CanReplace": func() error { return gitbranch.CanReplace(ctx, dir, "main", "main", "main", dir) },
		"CanTake":    func() error { return gitbranch.CanTake(ctx, dir, "main", "main") },
		"Besides":    func() error { _, err := gitbranch.Besides(ctx, dir, "main", "main", "main"); return err },
		"Markers":    func() error { _, err := gitbranch.Markers(ctx, dir, "main", "main"); return err },
		"Committed":  func() error { _, err := gitbranch.Committed(ctx, dir, "main", "main"); return err },
		"Reapply":    func() error { return gitbranch.Reapply(ctx, dir, "main", "main", dir) },
		"Rebase":     func() error { return gitbranch.Rebase(ctx, dir, "main", "main") },
		"Abandon":    func() error { return gitbranch.Abandon(ctx, dir) },
		"Park":       func() error { return gitbranch.Park(ctx, dir) },
		"Unpark":     func() error { return gitbranch.Unpark(ctx, dir) },
		"Blocking":   func() error { _, err := gitbranch.Blocking(ctx, dir, "main", "HEAD"); return err },
		"Merge":      func() error { return gitbranch.Merge(ctx, dir, "main", "Merge main") },
		"Continue":   func() error { return gitbranch.Continue(ctx, dir, "main", "HEAD") },
		"Before":     func() error { _, err := gitbranch.Before(ctx, dir, "main", "HEAD"); return err },
		"Undo":       func() error { _, err := gitbranch.Undo(ctx, dir, "main", "HEAD", "undo"); return err },
	} {
		if err := ask(); err == nil || !strings.Contains(err.Error(), dir) {
			t.Errorf("%s = %v, want an error about %s", what, err, dir)
		}
	}
}

// A branch or a commit that is not there is told apart from one that has moved.
func TestForward_NothingThere(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	tip := commit(t, work, "mine.txt", "mine\n")
	stopped, stop := context.WithCancelCause(t.Context())
	reason := errors.New("the task is taken out")
	stop(reason)
	for what, move := range map[string]func(context.Context, string, string, string) error{"Forward": gitbranch.Forward, "CanForward": gitbranch.CanForward} {
		if err := move(t.Context(), repo, "gone", tip); err == nil || !strings.Contains(err.Error(), "no branch gone") {
			t.Errorf("%s of a branch that is gone = %v", what, err)
		}
		if err := move(t.Context(), repo, "main", "0123456789012345678901234567890123456789"); err == nil || errors.Is(err, gitbranch.ErrMoved) {
			t.Errorf("%s to a commit that is not there = %v", what, err)
		}
		if err := move(stopped, repo, "main", tip); !errors.Is(err, reason) && !errors.Is(err, context.Canceled) {
			t.Errorf("%s after the end = %v", what, err)
		}
	}
	if got := git(t, repo, "rev-parse", "main"); got == tip {
		t.Error("main has moved")
	}
}

// Another git command may hold a lock for a moment. That is neither a branch that
// has moved nor a conflict, and what git said is kept.
func TestLocked(t *testing.T) {
	t.Parallel()
	repo, work := withWork(t)
	tip := commit(t, work, "mine.txt", "mine\n")
	was := git(t, repo, "rev-parse", "main")

	write(t, repo, ".git/index.lock", "")
	err := gitbranch.Forward(t.Context(), repo, "main", tip)
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); !ok || len(blocked.Files) != 0 || !strings.Contains(blocked.Said, "index.lock") {
		t.Errorf("Forward with a lock in the folder = %v", err)
	}
	if err := os.Remove(filepath.Join(repo, ".git/index.lock")); err != nil {
		t.Fatal(err)
	}

	git(t, repo, "switch", "-q", "--detach")
	write(t, repo, ".git/refs/heads/main.lock", "")
	if err := gitbranch.Forward(t.Context(), repo, "main", tip); err == nil || errors.Is(err, gitbranch.ErrMoved) || !strings.Contains(err.Error(), "main.lock") {
		t.Errorf("Forward with a lock on the branch = %v", err)
	}
	if got := git(t, repo, "rev-parse", "main"); got != was {
		t.Error("main has moved")
	}

	other := commit(t, repo, "b.txt", "other\n")
	write(t, repo, ".git/worktrees/work/index.lock", "")
	err = gitbranch.Rebase(t.Context(), work, other, other)
	if _, conflict := errors.AsType[*gitbranch.Conflict](err); err == nil || conflict {
		t.Errorf("Rebase with a lock in the working copy = %v", err)
	}
	if got := git(t, work, "rev-parse", "HEAD"); got != tip {
		t.Error("the work has moved")
	}
}

// What stops a branch or a rebase is said with the files, for the log.
func TestErrors(t *testing.T) {
	t.Parallel()
	for err, want := range map[error]string{
		&gitbranch.InTheWay{Folder: "/repo", Busy: true}:                    "in use by git in /repo",
		&gitbranch.InTheWay{Folder: "/repo", Files: []string{"a", "b"}}:     "uncommitted changes in /repo: a, b",
		&gitbranch.InTheWay{Folder: "/repo", Said: "the index is not free"}: "/repo: the index is not free",
		&gitbranch.Conflict{Files: []string{"a", "b"}}:                      "a, b",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not say %q", err, want)
		}
	}
}
