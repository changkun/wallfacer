// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// mirrored are the refs of the person's repository that a copy has as well.
var mirrored = []string{"refs/heads", "refs/remotes", "refs/tags"}

// refs returns what each ref below some names is at, and which are only other names of one.
func refs(ctx context.Context, dir string, below ...string) (at, sameAs map[string]string, err error) {
	out, err := output(ctx, dir, append([]string{"for-each-ref", "--format=%(refname) %(objectname) %(symref)"}, below...)...)
	if err != nil {
		return nil, nil, err
	}
	at, sameAs = map[string]string{}, map[string]string{}
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		switch len(fields) {
		case 2:
			at[fields[0]] = fields[1]
		case 3:
			sameAs[fields[0]] = fields[2]
		}
	}
	return at, sameAs, nil
}

// mirror gives the copy the refs of theirs. One that has commits which only the copy has is
// left as it is, and so is the branch that the copy is on.
func (t theirs) mirror(ctx context.Context, repo string) error {
	want, sameAs, err := refs(ctx, t.folder, mirrored...)
	if err != nil {
		return err
	}
	have, haveSame, err := refs(ctx, repo, mirrored...)
	if err != nil {
		return err
	}
	stays, err := t.ownRefs(ctx, repo, have, want)
	if err != nil {
		return err
	}
	var gone, changed []string
	for ref := range have {
		if _, there := want[ref]; !there && !stays[ref] {
			gone = append(gone, "delete "+ref)
		}
	}
	for ref, object := range want {
		if have[ref] != object && !stays[ref] && !inTheWay(ref, stays) {
			changed = append(changed, "update "+ref+" "+object)
		}
	}
	// One after the other, because a name can have been a branch and be a folder of them now.
	slices.Sort(gone)
	slices.Sort(changed)
	if err := updateRefs(ctx, repo, gone); err != nil {
		return err
	}
	if err := updateRefs(ctx, repo, changed); err != nil {
		return err
	}
	for name, ref := range sameAs {
		if haveSame[name] == ref {
			continue
		}
		if err := run(ctx, repo, "symbolic-ref", name, ref); err != nil {
			return err
		}
	}
	const many = 100 // each is a file of its own until they are packed
	if len(changed) > many {
		return run(ctx, repo, "pack-refs", "--all")
	}
	return nil
}

// ownRefs returns the refs of a copy that belong to its work.
func (t theirs) ownRefs(ctx context.Context, repo string, have, want map[string]string) (map[string]bool, error) {
	own := map[string]bool{}
	for _, name := range []string{"HEAD", workRef} {
		if branch, err := output(ctx, repo, "symbolic-ref", "-q", name); err == nil {
			own[branch] = true
		}
	}
	differ := map[string]bool{}
	for ref, object := range have {
		if want[ref] != object && !own[ref] {
			differ[object] = true
		}
	}
	objects := slices.Sorted(maps.Keys(differ))
	notThere, err := missing(ctx, t.folder, objects)
	if err != nil {
		return nil, err
	}
	// The person can have removed a branch and its commits. Then nobody has them.
	nowhere, err := missing(ctx, repo, objects)
	if err != nil {
		return nil, err
	}
	for ref, object := range have {
		if want[ref] != object && notThere[object] && !nowhere[object] {
			own[ref] = true
		}
	}
	return own, nil
}

// inTheWay reports whether a ref cannot be made beside those that stay, because a name is
// either a ref or a folder of refs.
func inTheWay(ref string, stays map[string]bool) bool {
	for other := range stays {
		if strings.HasPrefix(ref, other+"/") || strings.HasPrefix(other, ref+"/") {
			return true
		}
	}
	return false
}

// Start returns the commit that the work of a copy builds on, or "" for a folder that is no
// copy of a repository.
func Start(ctx context.Context, dir string) (string, error) {
	repo := repositoryOf(dir)
	if !there(filepath.Join(repo, "HEAD")) {
		return "", nil
	}
	return tip(ctx, repo, startRef)
}

// Rebased records that the work was put on another commit of the person's repository.
func (c Copy) Rebased(ctx context.Context, onto string) error {
	if err := setRef(ctx, c.Folder, c.kept()+"start", onto); err != nil {
		return err
	}
	return setRef(ctx, c.repository(), startRef, onto)
}

// keep has the person's repository hold everything that the work needs from it. That is where
// the work starts, and what an agent has merged since: the person can remove such a branch.
func (c Copy) keep(ctx context.Context) error {
	at, sameAs, err := refs(ctx, c.repository(), "refs/heads", "refs/wallfacer")
	if err != nil {
		return err
	}
	head, err := tip(ctx, c.repository(), "HEAD")
	if err != nil {
		return err
	}
	start := at[startRef]
	borrowed, err := c.borrowed(ctx, start, branchesOf(at), []string{head, at[sameAs[workRef]]})
	if err != nil {
		return err
	}
	want := map[string]string{}
	if start != "" {
		want[c.kept()+"start"] = start
	}
	for _, commit := range borrowed {
		want[c.kept()+commit] = commit
	}
	have, _, err := refs(ctx, c.Folder, c.kept())
	if err != nil {
		return err
	}
	var changes []string
	for ref, commit := range want {
		if have[ref] != commit {
			changes = append(changes, "update "+ref+" "+commit)
		}
	}
	for ref := range have {
		if want[ref] == "" {
			changes = append(changes, "delete "+ref)
		}
	}
	return updateRefs(ctx, c.Folder, changes)
}

func branchesOf(at map[string]string) (commits []string) {
	for ref, commit := range at {
		if strings.HasPrefix(ref, "refs/heads/") {
			commits = append(commits, commit)
		}
	}
	return commits
}

// borrowed returns the commits of the person's repository that the work since start is made
// directly on. The work is at some commits, of which one can be "", and on the branches of the copy.
func (c Copy) borrowed(ctx context.Context, start string, branches, work []string) ([]string, error) {
	repo := c.repository()
	work = slices.DeleteFunc(slices.Compact(work), func(commit string) bool { return commit == "" })
	heads := slices.Concat(branches, work)
	onlyHere, err := missing(ctx, c.Folder, heads)
	if err != nil {
		return nil, err
	}
	since := []string{"--parents"}
	for _, commit := range heads {
		if onlyHere[commit] {
			since = append(since, commit)
		}
	}
	borrowed := slices.DeleteFunc(work, func(commit string) bool { return commit == start || onlyHere[commit] })
	if len(since) == 1 {
		return borrowed, nil
	}
	if start != "" {
		since = append(since, "^"+start)
	}
	// What the copy has none of, it cannot have merged. So this is a walk over the work, and
	// over what was merged into it.
	out, err := git(ctx, repo, "", append([]string{"rev-list"}, since...)...)
	if err != nil {
		return nil, err
	}
	parents := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		commits := strings.Fields(line)
		parents[commits[0]] = commits[1:]
	}
	onlyHere, err = missing(ctx, c.Folder, slices.Collect(maps.Keys(parents)))
	if err != nil {
		return nil, err
	}
	for commit := range onlyHere {
		for _, parent := range parents[commit] {
			if _, since := parents[parent]; since && !onlyHere[parent] {
				borrowed = append(borrowed, parent)
			}
		}
	}
	return borrowed, nil
}
