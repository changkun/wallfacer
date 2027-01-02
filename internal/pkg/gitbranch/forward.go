// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
)

// ErrMoved reports that a branch got commits which the new ones do not build on.
var ErrMoved = errors.New("the branch has moved")

// A Gone is a branch that was deleted or renamed since somebody chose it.
type Gone struct{ Repo, Branch string }

func (e *Gone) Error() string { return fmt.Sprintf("%s has no branch %s any more", e.Repo, e.Branch) }

// An InTheWay is what the person has in a folder that keeps its branch from being
// moved. Nothing was changed.
type InTheWay struct {
	Folder string   // where the branch is checked out
	Files  []string // changed there and not committed, as far as git named them
	Busy   bool     // the person is in the middle of a rebase, a merge or a search with bisect
	Said   string   // what git said
}

func (e *InTheWay) Error() string {
	switch {
	case e.Busy:
		return "the branch is in use by git in " + e.Folder
	case len(e.Files) > 0:
		return "uncommitted changes in " + e.Folder + ": " + strings.Join(e.Files, ", ")
	default:
		return "git does not move the branch in " + e.Folder + ": " + e.Said
	}
}

// Forward moves a branch of repo to a commit that builds on it. Where the branch
// is checked out, the files follow, beside what the person has changed in other
// ones. A branch that is ahead already stays.
//
// The move is short and is not broken off when ctx ends, because that would leave
// git's locks in the folder of the person.
func Forward(ctx context.Context, repo, branch, commit string) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	ctx = context.WithoutCancel(ctx)
	old, there, err := behind(ctx, repo, branch, commit)
	if err != nil || there {
		return err
	}
	if err := move(ctx, repo, branch, old, commit, func(folder string) error {
		// The branch is not named here, but git refuses when another one that
		// the commit does not build on was checked out in the meantime.
		_, err := git(ctx, folder, "-c", "merge.autoStash=false", "merge", "-q", "--no-stat", "--ff-only", "--no-overwrite-ignore", commit)
		return err
	}); err != nil {
		return err
	}
	if now, err := gitref.Tip(ctx, repo, Local(branch)); err != nil {
		return err
	} else if now != commit {
		return ErrMoved // the person was faster
	}
	return nil
}

// behind returns the commit of a branch that the given one builds on, or reports
// that the branch has the commit already.
func behind(ctx context.Context, repo, branch, commit string) (old string, there bool, err error) {
	old, err = gitref.Tip(ctx, repo, Local(branch))
	if err != nil {
		return "", false, err
	}
	if old == "" {
		return "", false, &Gone{repo, branch}
	}
	if old == commit {
		return old, true, nil
	}
	alone, missing, err := Apart(ctx, repo, old, commit)
	if err == nil && missing > 0 && alone > 0 {
		err = ErrMoved
	}
	return old, err == nil && missing == 0, err
}

// CanForward returns the error that Forward would have now, and moves nothing.
func CanForward(ctx context.Context, repo, branch, commit string) error {
	old, there, err := behind(ctx, repo, branch, commit)
	if err != nil || there {
		return err
	}
	return canMove(ctx, repo, branch, old, commit)
}

// Reapply puts the commits that only the branch itself has on top of the commit onto. It is what a
// person does with a rebase, but in a copy, so that a [Conflict] leaves their folder as it was. The
// copy is in the folder temporary, see [ForgetCopies].
func Reapply(ctx context.Context, repo, branch, onto, temporary string) error {
	old, err := gitref.Tip(ctx, repo, Local(branch))
	if err != nil {
		return err
	}
	commit, err := again(ctx, repo, old, onto, "", temporary)
	if err != nil {
		return err
	}
	return exchange(ctx, repo, branch, old, commit)
}

// Replace moves a branch to a commit that has the work up to the commit from in another form. What
// the branch has got since then goes on top of it, as with [Reapply]. It returns [ErrMoved] when
// the branch does not have the commit from any more.
func Replace(ctx context.Context, repo, branch, from, to, temporary string) error {
	now, commit, err := replaced(ctx, repo, branch, from, to, temporary)
	if err != nil {
		return err
	}
	return exchange(ctx, repo, branch, now, commit)
}

// CanReplace returns the error that Replace would have now, and moves nothing.
func CanReplace(ctx context.Context, repo, branch, from, to, temporary string) error {
	now, commit, err := replaced(ctx, repo, branch, from, to, temporary)
	if err != nil {
		return err
	}
	return canMove(ctx, repo, branch, now, commit)
}

// replaced returns where a branch is, and the commit that Replace would move it to.
func replaced(ctx context.Context, repo, branch, from, to, temporary string) (now, commit string, err error) {
	if now, err = gitref.Tip(ctx, repo, Local(branch)); err != nil {
		return "", "", err
	}
	switch now {
	case from:
		return now, to, nil
	case "":
		return "", "", &Gone{Repo: repo, Branch: branch}
	}
	if has, err := Has(ctx, repo, now, from); err != nil {
		return "", "", err
	} else if !has {
		return "", "", ErrMoved
	}
	commit, err = again(ctx, repo, now, to, from, temporary)
	return now, commit, err
}

// again makes the commits up to old that come after the commit from once more on top of another one,
// and returns the last of them. Without from those are the ones that the other does not have.
func again(ctx context.Context, repo, old, onto, from, temporary string) (string, error) {
	dir, err := os.MkdirTemp(temporary, copyPrefix)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }() // what stays goes with the temporary folder
	copied := filepath.Join(dir, copyName)
	if _, err := git(ctx, repo, "worktree", "add", "-q", "--detach", copied, old); err != nil {
		return "", err
	}
	defer func() {
		// Git forgets a working copy whose folder is gone by itself.
		_ = cmdexec.Git(repo, "worktree", "remove", "--force", copied).WithContext(context.WithoutCancel(ctx)).Run()
	}()
	if from == "" {
		if from, err = Fork(ctx, copied, "HEAD", onto); err != nil {
			return "", err
		}
	}
	if err := Rebase(ctx, copied, onto, from); err != nil {
		return "", err
	}
	return gitref.Tip(ctx, copied, "HEAD")
}

// exchange moves a branch between two commits of which neither has to have the other. Where it is
// checked out the files follow, beside what the person has changed in other ones.
func exchange(ctx context.Context, repo, branch, from, to string) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	ctx = context.WithoutCancel(ctx) // see Forward
	return move(ctx, repo, branch, from, to, func(folder string) error {
		_, err := git(ctx, folder, "checkout", "-q", "--no-overwrite-ignore", "-B", branch, to)
		return err
	})
}

// CanTake returns the [InTheWay] that would keep a branch from the changes of another commit now,
// and moves nothing.
func CanTake(ctx context.Context, repo, branch, commit string) error {
	return canMove(ctx, repo, branch, Local(branch), commit)
}

func canMove(ctx context.Context, repo, branch, from, to string) error {
	folder, busy, err := holder(ctx, repo, branch)
	if err != nil || folder == "" {
		return err
	}
	if busy {
		return &InTheWay{Folder: folder, Busy: true}
	}
	files, err := Blocking(ctx, folder, from, to)
	if err != nil || len(files) == 0 {
		return err
	}
	return &InTheWay{Folder: folder, Files: files}
}

// move moves a branch from one commit to another: with checkedOut in the folder
// that has it checked out, and without touching any folder when none has.
func move(ctx context.Context, repo, branch, from, to string, checkedOut func(folder string) error) error {
	folder, busy, err := holder(ctx, repo, branch)
	switch {
	case err != nil:
		return err
	case busy:
		return &InTheWay{Folder: folder, Busy: true}
	case folder == "":
		if _, err := git(ctx, repo, "update-ref", "-m", "wallfacer: work landed", Local(branch), to, from); err != nil {
			if now, tipErr := gitref.Tip(ctx, repo, Local(branch)); tipErr == nil && now != from {
				return ErrMoved
			}
			return err
		}
		return nil
	}
	if err := checkedOut(folder); err != nil {
		files, blockErr := Blocking(ctx, folder, from, to)
		if blockErr != nil {
			return errors.Join(err, blockErr)
		}
		return &InTheWay{Folder: folder, Files: files, Said: err.Error()}
	}
	return nil
}

// Blocking returns the files that differ between two commits and that the person
// has changed in folder, or added there, without a commit.
func Blocking(ctx context.Context, folder, from, to string) ([]string, error) {
	at, err := hashes(ctx, folder, from, to)
	if err != nil {
		return nil, err
	}
	coming, err := gitchanges.Between(ctx, folder, at[0], at[1])
	if err != nil || len(coming) == 0 {
		return nil, err
	}
	mine, err := gitchanges.Uncommitted(ctx, folder)
	return slices.DeleteFunc(coming, func(name string) bool { return !slices.Contains(mine, name) }), err
}

// holder returns the folder that has the branch checked out, or "". It is busy
// when git moves the branch itself at the end of what goes on there.
func holder(ctx context.Context, repo, branch string) (folder string, busy bool, err error) {
	folders, err := foldersOf(ctx, repo)
	if err != nil {
		return "", false, err
	}
	for _, f := range folders {
		if _, err := os.Stat(f.path); err != nil {
			continue // git has not noticed yet that the folder is gone
		}
		if f.ref == Local(branch) {
			command, err := Unfinished(ctx, f.path)
			return f.path, command != "", err
		}
		if f.ref != "" {
			continue
		}
		if uses, err := returnsTo(ctx, f.path, branch); err != nil || uses {
			return f.path, uses, err
		}
	}
	return "", false, nil
}

// A workFolder is a folder with the files of a repository.
type workFolder struct {
	path string
	ref  string // of the branch, or "" when only a commit is checked out
}

// foldersOf returns the folders with the files of a repository. Git is asked for them only when
// there can be more than repo itself.
func foldersOf(ctx context.Context, repo string) ([]workFolder, error) {
	if place, ok := gitfolder.Top(repo); ok && place.Own == place.Common {
		if _, err := os.Stat(filepath.Join(place.Common, "worktrees")); errors.Is(err, fs.ErrNotExist) {
			ref, err := gitref.Follow(ctx, repo, "HEAD")
			return []workFolder{{repo, ref}}, err
		}
	}
	out, err := cmdexec.Git(repo, "worktree", "list", "--porcelain").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list the working copies of %s: %w", repo, err)
	}
	var folders []workFolder
	for entry := range strings.SplitSeq(out, "\n\n") {
		var folder workFolder
		bare := false
		for _, line := range lines(entry) {
			key, value, _ := strings.Cut(line, " ")
			switch key {
			case "worktree":
				folder.path = value
			case "branch":
				folder.ref = value
			case "bare":
				bare = true
			}
		}
		if !bare { // that one has no files
			folders = append(folders, folder)
		}
	}
	return folders, nil
}

// returnsTo reports whether a rebase or a bisect goes on in a folder that began
// on the branch and ends there.
func returnsTo(ctx context.Context, folder, branch string) (bool, error) {
	at, err := gitfolder.Of(ctx, folder)
	if err != nil {
		return false, err
	}
	for file, name := range map[string]string{
		filepath.Join("rebase-merge", "head-name"): Local(branch),
		filepath.Join("rebase-apply", "head-name"): Local(branch),
		"BISECT_START": branch,
	} {
		began, err := os.ReadFile(filepath.Join(at.Own, file))
		if err == nil && strings.TrimSpace(string(began)) == name {
			return true, nil
		}
	}
	return false, nil
}
