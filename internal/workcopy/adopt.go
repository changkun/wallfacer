// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/product"
)

// Adopt makes a copy of a worktree of the person's repository, whose branch has work that
// builds on start. The files stay where they are, with what is not committed and with what is
// unfinished. The repository then has neither the worktree nor the branch any more. A worktree
// whose folder is gone becomes a copy whose files are away.
func (c Copy) Adopt(ctx context.Context, branch, start string) error {
	if err := c.adopt(ctx, branch, start); err != nil {
		return fmt.Errorf("make the worktree %s a working copy of its own: %w", c.Dir, err)
	}
	return nil
}

func (c Copy) adopt(ctx context.Context, branch, start string) error {
	entry, err := c.entry(ctx)
	if err != nil {
		return err
	}
	if c.State() == Lost {
		commit, err := gitref.Tip(ctx, c.Folder, "refs/heads/"+branch)
		if err != nil {
			return err
		}
		if commit == "" {
			return ErrLost
		}
		err = c.borrow(ctx, branch, start, commit, func(from theirs, repo string) error {
			return takeOver(ctx, from, repo, entry, start, commit)
		})
		if err != nil {
			return err
		}
	}
	if c.State() == Unlinked {
		if err := c.Open(ctx); err != nil {
			return err
		}
	}
	// From here on nothing needs what is in the person's repository, except for the commits.
	if err := c.keepNow(ctx); err != nil {
		return err
	}
	if entry != "" {
		if err := os.RemoveAll(entry); err != nil {
			return err
		}
	}
	return c.dropBranch(ctx, branch)
}

// entry returns the folder in which git keeps what it knows about the worktree at c.Dir, or
// "" when there is none.
func (c Copy) entry(ctx context.Context) (string, error) {
	place, err := gitfolder.Of(ctx, c.Folder)
	if err != nil {
		return "", err
	}
	worktrees := filepath.Join(place.Common, "worktrees")
	entries, err := filepath.Glob(filepath.Join(worktrees, "*", "gitdir"))
	if err != nil {
		return "", err
	}
	link := filepath.Join(c.Dir, ".git")
	for _, entry := range entries {
		if at := named(entry, ""); at != "" && (samePlace(at, link) || samePlace(product.Moved(at), link)) {
			return filepath.Dir(entry), nil
		}
	}
	// A worktree whose folder has moved still names its entry, which has the path of before. An
	// entry whose path leads to something is the one of another worktree, whatever is in the
	// file: an agent can write it.
	entry := named(link, "gitdir: ")
	if entry == "" || !samePlace(filepath.Dir(entry), worktrees) {
		return "", nil
	}
	if at := named(filepath.Join(entry, "gitdir"), ""); at == "" || there(at) {
		return "", nil
	}
	return entry, nil
}

// named returns the path that a file of git holds after a word, or "". Git can be set to write
// it from the folder of the file on.
func named(file, word string) string {
	content, err := os.ReadFile(file)
	path, found := strings.CutPrefix(strings.TrimSpace(string(content)), word)
	if err != nil || !found || path == "" {
		return ""
	}
	if path = filepath.FromSlash(path); !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(file), path)
	}
	return path
}

// MovedFrom has git find a copy that was at another path until now, or the worktree of an
// earlier Neutron. Without it, no command works in the files of a copy, and git forgets what is
// staged in a worktree when it tidies up.
func (c Copy) MovedFrom(ctx context.Context, was string) error {
	if linked(c.Dir, repositoryOf(was)) {
		return c.link()
	}
	if there(c.repository()) {
		return nil // it is done, or the files are away and get their link with the next ones
	}
	entry, err := Copy{Folder: c.Folder, Dir: was}.entry(ctx)
	if err != nil || entry == "" {
		return err
	}
	return replace(filepath.Join(entry, "gitdir"), []byte(filepath.ToSlash(filepath.Join(c.Dir, ".git"))+"\n"))
}

// samePlace compares two paths of which git has written one, with all links resolved.
func samePlace(a, b string) bool {
	return resolved(filepath.Clean(a)) == resolved(filepath.Clean(b))
}

// resolved resolves the links in the part of a path that is there.
func resolved(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolved(dir), filepath.Base(path))
}

// takeOver puts into the repository of a copy what only the worktree had: its commits, its
// index, and an operation of git that is unfinished.
func takeOver(ctx context.Context, from theirs, repo, entry, start, commit string) error {
	objects := []string{commit, "^" + start}
	if entry != "" {
		if err := copyEntry(entry, repo); err != nil {
			return err
		}
		head, err := gitref.Tip(ctx, repo, "HEAD")
		if err != nil {
			return err
		}
		// What is added and not committed is in no commit.
		added, err := output(ctx, repo, "diff-index", "--cached", "--no-renames", "--diff-filter=AMT", head)
		if err != nil {
			return err
		}
		objects = append(objects, head)
		for line := range strings.Lines(added) {
			if fields := strings.Fields(line); len(fields) > 3 && fields[1] != "160000" { // the commit of a submodule is elsewhere
				objects = append(objects, fields[3])
			}
		}
	}
	pack := exec.CommandContext(ctx, "git", "pack-objects", "--revs", "--stdout", "-q")
	pack.Dir = from.folder
	content, err := read(ctx, pack, strings.Join(objects, "\n")+"\n")
	if err != nil {
		return err
	}
	_, err = git(ctx, repo, string(content), "index-pack", "--stdin", "--fix-thin")
	return err
}

// copyEntry copies what git keeps for a worktree. The rest says where the worktree is, or that
// a command which nobody runs any more has locked it.
func copyEntry(entry, repo string) error {
	return filepath.WalkDir(entry, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(entry, path)
		if err != nil {
			return err
		}
		to := filepath.Join(repo, name)
		switch {
		case d.IsDir():
			return os.MkdirAll(to, 0o755)
		case name == "gitdir", name == "commondir", name == "locked", name == "config.worktree", strings.HasSuffix(name, ".lock"):
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(to, content, 0o644)
	})
}

// dropBranch removes the branch of a task from the person's repository, if the copy has all
// that is on it and nobody has checked it out.
func (c Copy) dropBranch(ctx context.Context, branch string) error {
	ref := "refs/heads/" + branch
	at, err := gitref.Tip(ctx, c.Folder, ref)
	if err != nil || at == "" {
		return err
	}
	if err := run(ctx, c.repository(), "merge-base", "--is-ancestor", at, workRef); err != nil {
		if saidNo(err) {
			return nil // somebody went on with it
		}
		return err
	}
	return c.deleteBranch(ctx, branch)
}

// deleteBranch deletes a branch of the person's repository, unless somebody has it checked out.
func (c Copy) deleteBranch(ctx context.Context, branch string) error {
	ref := "refs/heads/" + branch
	is, err := output(ctx, c.Folder, "for-each-ref", "--format=%(refname) %(worktreepath)", ref)
	if err != nil || is != ref { // there is none, or its worktree follows
		return err
	}
	return run(context.WithoutCancel(ctx), c.Folder, "branch", "-q", "-D", branch)
}

// An earlier version named its branches so. Those of a review had nothing that anybody needs.
var (
	branchOfTask   = regexp.MustCompile(`^task/[0-9a-f]{8}$`)
	branchOfReview = regexp.MustCompile(`^review-critic-[0-9a-f]{8}$`)
)

// DropBranches deletes the branches that earlier versions have left in the repository of a
// folder and that no worktree is on. A branch whose commits are nowhere else stays, and is
// returned.
func DropBranches(ctx context.Context, folder string) (stay []string, err error) {
	out, err := output(ctx, folder, "for-each-ref", "--format=%(refname:lstrip=2) %(worktreepath)", "refs/heads/task", "refs/heads/review-critic-*")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(out) {
		branch, worktree, _ := strings.Cut(strings.TrimSpace(line), " ")
		if worktree != "" || !branchOfTask.MatchString(branch) && !branchOfReview.MatchString(branch) {
			continue
		}
		if branchOfTask.MatchString(branch) {
			alone, err := output(ctx, folder, "rev-list", "-n", "1", "refs/heads/"+branch, "--not", "--exclude="+branch, "--branches", "--remotes", "--tags", "HEAD")
			if err != nil {
				return stay, err
			}
			if alone != "" {
				stay = append(stay, branch)
				continue
			}
		}
		if err := run(context.WithoutCancel(ctx), folder, "branch", "-q", "-D", branch); err != nil {
			return stay, err
		}
	}
	return stay, nil
}

func (c Copy) forgetWorktree(ctx context.Context, branch string) error {
	entry, err := c.entry(ctx)
	if err != nil {
		return err
	}
	if entry != "" {
		if err := os.RemoveAll(entry); err != nil {
			return err
		}
	}
	return c.deleteBranch(ctx, branch)
}
