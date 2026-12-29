// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
)

// Upstream returns the name that the branch has on the remote, which is its own
// name unless the person has set another one.
func Upstream(ctx context.Context, repo, branch string) string {
	list, err := gitsettings.Of(ctx, repo)
	if err != nil {
		return branch // whoever goes on with the repository hears what is wrong with it
	}
	name, ok := strings.CutPrefix(list.Value("branch."+branch+".merge"), Local(""))
	if !ok || list.Value("branch."+branch+".remote") != "origin" {
		return branch
	}
	return name
}

// Followed returns the ref that the branch which is checked out in dir follows, such as
// "refs/remotes/origin/main", whatever its remote is called. It is "" when there is none, also when
// that has no such branch any more.
func Followed(ctx context.Context, dir string) (string, error) {
	branch, err := gitref.Branch(ctx, dir)
	if err != nil || branch == "" {
		return "", err
	}
	list, err := gitsettings.Of(ctx, dir)
	if err != nil {
		return "", err
	}
	ref, known := followedIn(list, branch)
	if !known {
		if ref, err = cmdexec.Git(dir, "for-each-ref", "--format=%(upstream)", Local(branch)).WithContext(ctx).Output(); err != nil {
			return "", fmt.Errorf("find what %s in %s follows: %w", branch, dir, err)
		}
	}
	if ref == "" {
		return "", nil
	}
	if tip, err := gitref.Tip(ctx, dir, ref); err != nil || tip == "" {
		return "", err
	}
	return ref, nil
}

// followedIn returns the ref that a branch follows by the settings, or "". It is not known when
// a remote has other settings for its branches than git gives it.
func followedIn(list gitsettings.List, branch string) (ref string, known bool) {
	remote, merges := list.Value("branch."+branch+".remote"), list.All("branch."+branch+".merge")
	if remote == "" || len(merges) == 0 {
		return "", true
	}
	name, isBranch := strings.CutPrefix(merges[0], Local(""))
	usual := []string{"+refs/heads/*:refs/remotes/" + remote + "/*"}
	switch {
	case len(merges) > 1 || !isBranch:
		return "", false
	case remote == ".":
		return merges[0], true
	case !slices.Equal(list.All("remote."+remote+".fetch"), usual):
		return "", false
	default:
		return "refs/remotes/" + remote + "/" + name, true
	}
}
