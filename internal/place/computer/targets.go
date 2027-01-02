// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"path/filepath"
	"strconv"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// ID is the path of what all worktrees of a repository share.
func (r repository) ID(ctx context.Context) string {
	dir := string(r)
	if at, err := gitfolder.Of(ctx, dir); err == nil {
		dir = at.Common
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}
	return filepath.Clean(dir)
}

func (r repository) Target(ctx context.Context, branch string) (place.Target, error) {
	if branch == "" {
		var err error
		if branch, err = checkedOut(ctx, string(r)); err != nil {
			return place.Target{}, err
		}
	}
	return tipsAt(ctx, string(r), branch, gitbranch.Upstream(ctx, string(r), branch))
}

// Base has commits that only this computer has pushed along with the work. When the remote has others,
// a person decides.
func (r repository) Base(ctx context.Context, branch string, land shipchoice.Land, syncs *store.Syncs) (place.Base, error) {
	at, err := r.Target(ctx, branch)
	base := place.Base{Target: at}
	if err != nil {
		return base, err
	}
	if syncs != nil && at.Here != "" {
		onto, err := r.toSync(ctx, *syncs, at.Here)
		if err != nil || onto != "" {
			base.Commit, base.Syncs = onto, onto != ""
			return base, err
		}
	}
	switch {
	case land.ByPull(): // the host merges into its own branch, whatever is here
		base.Commit = at.Remote
	case land == shipchoice.LandHere || at.Remote == "":
		base.Commit = at.Here
	case at.Here == "":
		base.Commit = at.Remote
	default:
		here, remote, err := gitbranch.Apart(ctx, string(r), at.Here, at.Remote)
		switch {
		case err != nil:
			return base, err
		case here > 0 && remote > 0:
			base.Ahead, base.Behind = here, remote
		case here > 0:
			base.Commit = at.Here
		default:
			base.Commit = at.Remote
		}
	}
	return base, nil
}

// toSync returns the commit of the remote that a task has to bring together with a branch that is at
// the commit here. It is empty when that is done, and when the person has moved the branch elsewhere.
func (r repository) toSync(ctx context.Context, syncs store.Syncs, here string) (string, error) {
	onto, err := gitref.Tip(ctx, string(r), syncs.Onto)
	if err != nil || onto == "" {
		return "", err
	}
	if has, err := gitbranch.Has(ctx, string(r), here, syncs.Commit); err != nil || !has {
		return "", err
	}
	if has, err := gitbranch.Has(ctx, string(r), here, onto); err != nil || has {
		return "", err
	}
	return onto, nil
}

func (r repository) IsPartOf(ctx context.Context, commit, history string) (bool, error) {
	return gitbranch.Has(ctx, string(r), history, commit)
}

func (r repository) Bring(ctx context.Context, commit string, from place.Source) (bool, error) {
	here, err := gitref.Tip(ctx, string(r), commit)
	if err != nil || here != "" {
		return here != "", err
	}
	var refs []string
	switch {
	case from.Branch != "":
		branch := gitbranch.Local(from.Branch)
		there, err := gitremote.Refs(ctx, string(r), branch)
		if err != nil || there[""] == "" { // others can begin with its name
			return false, err
		}
		refs = append(refs, branch)
	case from.Pull != 0:
		refs = append(refs, "refs/pull/"+strconv.Itoa(from.Pull)+"/head")
	}
	if err := gitremote.Fetch(ctx, string(r), refs...); err != nil {
		return false, err
	}
	here, err = gitref.Tip(ctx, string(r), commit)
	return here != "", err
}

func (r repository) BeforeMerge(ctx context.Context, merged, head, tip string) (string, bool, error) {
	if all, err := gitbranch.Has(ctx, string(r), head, tip); err != nil || !all {
		return "", false, err
	}
	before, err := gitbranch.Before(ctx, string(r), merged, head)
	return before, err == nil, err
}

func (r repository) Publish(ctx context.Context, commit, branch string) error {
	return refused(gitremote.Push(ctx, string(r), commit+":"+gitbranch.Local(branch)))
}

func (r repository) Unpublish(ctx context.Context, branch, commit string) error {
	return refused(gitremote.Replace(ctx, string(r), gitbranch.Local(branch), commit, ""))
}
