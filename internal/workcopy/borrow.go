// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A theirs is where the repository of the person has what a copy uses.
type theirs struct {
	folder string
	common string // the repository, which several worktrees can share
	own    string // what git keeps for this folder; the same as common unless it is a worktree
	config configuration
}

func lookAt(ctx context.Context, folder string) (theirs, error) {
	place, err := gitfolder.Of(ctx, folder)
	if err != nil {
		return theirs{}, err
	}
	config, err := configured(ctx, folder)
	if err != nil {
		return theirs{}, err
	}
	return theirs{folder: folder, common: place.Common, own: place.Own, config: config}, nil
}

// borrow makes the repository of a copy whose work is on a branch, at a commit of the person's
// repository, and builds on start. more puts something into it before anybody uses it. The
// repository is in its place only when all of it is there.
func (c Copy) borrow(ctx context.Context, branch, start, commit string, more func(from theirs, repo string) error) error {
	from, err := lookAt(ctx, c.Folder)
	if err != nil {
		return err
	}
	// First, so that there is no moment in which git may remove what the copy needs.
	if err := setRef(ctx, c.Folder, c.kept()+"start", start); err != nil {
		return err
	}
	repo := c.repository()
	next := repo + ".new"
	if err := os.RemoveAll(next); err != nil { // of a start that was cut off
		return err
	}
	if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
		return err
	}
	if err := from.lend(ctx, next, branch); err != nil {
		return err
	}
	if err := from.fill(ctx, next, "refs/heads/"+branch, start, commit); err != nil {
		return err
	}
	if more != nil {
		if err := more(from, next); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(repo); err != nil { // without a HEAD, or it would not be made anew
		return err
	}
	return wholefile.Rename(next, repo)
}

// lend makes a repository at repo that has the objects and the settings of theirs. It is on the
// branch of the work from the beginning: a new repository is on the one that the settings of the
// person name, often main, which would then count as the work and not be theirs.
func (t theirs) lend(ctx context.Context, repo, branch string) error {
	if err := run(ctx, filepath.Dir(repo), "init", "-q", "--bare", "--template=", "--initial-branch="+branch, "--object-format="+cmp.Or(t.config.value("extensions.objectFormat"), "sha1"), repo); err != nil {
		return err
	}
	info := filepath.Join(repo, "info")
	for _, dir := range []string{info, filepath.Join(repo, "objects", "info")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "objects", "info", "alternates"), []byte(filepath.ToSlash(filepath.Join(t.common, "objects"))+"\n"), 0o644); err != nil {
		return err
	}
	if err := t.settle(repo); err != nil {
		return err
	}
	if err := copyIfNewer(filepath.Join(t.own, "info", "sparse-checkout"), filepath.Join(info, "sparse-checkout")); err != nil {
		return err
	}
	return t.refresh(ctx, repo)
}

// copyIfNewer copies a file that is there and was changed after its copy.
func copyIfNewer(from, to string) error {
	theirs, err := os.Stat(from)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if ours, err := os.Stat(to); err == nil && !theirs.ModTime().After(ours.ModTime()) {
		return nil
	}
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, content, 0o644)
}

// Refresh brings into a copy what has changed in the person's repository: its settings, its
// branches and tags, and what it knows of the remotes. The work stays as it is. Nothing may
// work in the copy meanwhile.
func (c Copy) Refresh(ctx context.Context) error {
	from, err := lookAt(ctx, c.Folder)
	if err == nil {
		err = unlock(c.repository())
	}
	if err == nil {
		err = from.refresh(ctx, c.repository())
	}
	if err == nil {
		err = c.refreshRefs(ctx)
	}
	if err != nil {
		return fmt.Errorf("bring the working copy of %s up to date: %w", c.Folder, err)
	}
	return nil
}

// refreshRefs is Refresh for the branches and tags of both repositories.
func (c Copy) refreshRefs(ctx context.Context) error {
	theirs, err := refsOf(ctx, c.Folder, append([]string{c.kept()}, mirrored...)...)
	if err != nil {
		return err
	}
	ours, err := refsOf(ctx, c.repository(), append([]string{"refs/wallfacer"}, mirrored...)...)
	if err != nil {
		return err
	}
	if err := c.mirror(ctx, theirs, ours); err != nil {
		return err
	}
	return c.keep(ctx, theirs, ours)
}

// refresh brings the settings and the files of theirs into a copy.
func (t theirs) refresh(ctx context.Context, repo string) error {
	if err := t.writeSettings(ctx, repo); err != nil {
		return err
	}
	for _, name := range []string{"exclude", "attributes"} { // what an agent has added stays until the person changes theirs
		if err := copyIfNewer(filepath.Join(t.common, "info", name), filepath.Join(repo, "info", name)); err != nil {
			return err
		}
	}
	return t.copyShallow(repo)
}

// copyShallow tells the copy where the history of theirs ends, in a repository that does not
// have all of it. What the copy has fetched itself can end elsewhere, and that stays.
func (t theirs) copyShallow(repo string) error {
	mine, was := filepath.Join(repo, "shallow"), filepath.Join(repo, "wallfacer-shallow")
	now, err := endsOf(t.common)
	if err != nil {
		return err
	}
	have, err := endsOf(repo)
	if err != nil {
		return err
	}
	before, err := commitsIn(was)
	if err != nil {
		return err
	}
	var all, given strings.Builder
	for commit := range now {
		given.WriteString(commit + "\n")
		all.WriteString(commit + "\n")
	}
	for commit := range have {
		if !before[commit] && !now[commit] {
			all.WriteString(commit + "\n")
		}
	}
	if all.Len() == 0 { // an empty file would still count as a history with an end
		if err := remove(mine); err != nil {
			return err
		}
		return remove(was)
	}
	if err := replace(was, []byte(given.String())); err != nil {
		return err
	}
	return replace(mine, []byte(all.String()))
}

// endsOf returns the commits whose parents a repository does not have, because it was cloned or
// fetched with a limit.
func endsOf(repo string) (map[string]bool, error) { return commitsIn(filepath.Join(repo, "shallow")) }

func commitsIn(path string) (map[string]bool, error) {
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	commits := map[string]bool{}
	for commit := range strings.FieldsSeq(string(content)) {
		commits[commit] = true
	}
	return commits, nil
}
