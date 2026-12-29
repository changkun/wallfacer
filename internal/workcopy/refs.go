// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitref"
)

// mirrored are the refs of the person's repository that a copy has as well.
var mirrored = []string{"refs/heads", "refs/remotes", "refs/tags"}

// refs are those of a repository at one moment.
type refs struct {
	at     map[string]string // what each is at
	sameAs map[string]string // of those that are only another name of one, which
	head   string            // the branch that is checked out, or "" when it has no commit or there is none
}

// refsOf reads the refs below some names.
func refsOf(ctx context.Context, dir string, below ...string) (refs, error) {
	all, err := gitref.Below(ctx, dir, below...)
	if err != nil {
		return refs{}, err
	}
	r := refs{at: map[string]string{}, sameAs: map[string]string{}}
	for _, ref := range all {
		if ref.SameAs != "" {
			r.sameAs[ref.Name] = ref.SameAs
		} else {
			r.at[ref.Name] = ref.Object
		}
	}
	head, err := gitref.Branch(ctx, dir)
	if name := "refs/heads/" + head; r.at[name] != "" {
		r.head = name
	}
	return r, err
}

// below returns the refs of a repository that begin with one of the names.
func (r refs) below(names ...string) map[string]string {
	some := map[string]string{}
	for ref, object := range r.at {
		if slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(ref, name+"/") }) {
			some[ref] = object
		}
	}
	return some
}

// fill gives a new repository the refs of theirs and those of the work, which is on the branch
// that is checked out there, at a commit, and builds on start.
func (t theirs) fill(ctx context.Context, repo, work, start, commit string) error {
	from, err := refsOf(ctx, t.folder, mirrored...)
	if err != nil {
		return err
	}
	all := refs{at: map[string]string{startRef: start, work: commit}, sameAs: map[string]string{"HEAD": work, workRef: work}}
	stays := map[string]bool{work: true}
	for ref, object := range from.at {
		if !stays[ref] && !inTheWay(ref, stays) {
			all.at[ref] = object
		}
	}
	for name, ref := range from.sameAs {
		if !stays[name] && !inTheWay(name, stays) {
			all.sameAs[name] = ref
		}
	}
	return all.write(repo)
}

// write puts all refs into a repository that has none, in the files that git has them in: one with
// a line for each, and one for each other name.
func (r refs) write(repo string) error {
	var list strings.Builder
	list.WriteString("# pack-refs with: sorted \n")
	for _, ref := range slices.Sorted(maps.Keys(r.at)) {
		list.WriteString(r.at[ref] + " " + ref + "\n")
	}
	if err := os.WriteFile(filepath.Join(repo, "packed-refs"), []byte(list.String()), 0o644); err != nil {
		return err
	}
	for name, ref := range r.sameAs {
		file := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte("ref: "+ref+"\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// nameRefs gives a repository the other names of refs that it does not have, after so many refs
// were changed.
func nameRefs(ctx context.Context, repo string, want, have map[string]string, changed int) error {
	for name, ref := range want {
		if have[name] == ref {
			continue
		}
		if err := run(ctx, repo, "symbolic-ref", name, ref); err != nil {
			return err
		}
	}
	const many = 100 // each is a file of its own until they are packed
	if changed > many {
		return run(ctx, repo, "pack-refs", "--all")
	}
	return nil
}

// mirror gives the copy the refs of theirs, and brings ours up to date with it. One that has
// commits which only the copy has is left as it is, and so is the branch that the copy is on.
func (c Copy) mirror(ctx context.Context, theirs, ours refs) error {
	repo := c.repository()
	want, have := theirs.below(mirrored...), ours.below(mirrored...)
	stays, err := c.ownRefs(ctx, ours, have, want)
	if err != nil {
		return err
	}
	var gone, changed []string
	for ref := range have {
		if _, there := want[ref]; !there && !stays[ref] {
			gone = append(gone, "delete "+ref)
			delete(ours.at, ref)
		}
	}
	for ref, object := range want {
		if have[ref] != object && !stays[ref] && !inTheWay(ref, stays) {
			changed = append(changed, "update "+ref+" "+object)
			ours.at[ref] = object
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
	return nameRefs(ctx, repo, theirs.sameAs, ours.sameAs, len(changed))
}

// ownRefs returns the refs of a copy that belong to its work.
func (c Copy) ownRefs(ctx context.Context, ours refs, have, want map[string]string) (map[string]bool, error) {
	repo, own := c.repository(), map[string]bool{}
	for name, branch := range map[string]string{"HEAD": ours.head, workRef: ours.sameAs[workRef]} {
		if branch == "" { // git does not list the name of a branch without a commit
			var err error
			if branch, err = output(ctx, repo, "symbolic-ref", "-q", name); err != nil {
				continue
			}
		}
		own[branch] = true
	}
	differ := map[string]bool{}
	for ref, object := range have {
		if want[ref] != object && !own[ref] {
			differ[object] = true
		}
	}
	objects := slices.Sorted(maps.Keys(differ))
	notThere, err := missing(ctx, c.Folder, objects)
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
	return gitref.Tip(ctx, repo, startRef)
}

// Rebased records that the work was put on another commit of the person's repository.
func (c Copy) Rebased(ctx context.Context, onto string) error {
	if err := setRef(ctx, c.Folder, c.kept()+"start", onto); err != nil {
		return err
	}
	return setRef(ctx, c.repository(), startRef, onto)
}

// keep has the person's repository hold everything that the work needs from it. That is where
// the work starts, and what an agent has merged since: the person can remove such a branch. It
// gets the refs that both repositories have, at least those of Wallfacer and the branches of the copy.
func (c Copy) keep(ctx context.Context, theirs, ours refs) error {
	head := ours.at[ours.head]
	if head == "" {
		var err error
		if head, err = gitref.Tip(ctx, c.repository(), "HEAD"); err != nil {
			return err
		}
	}
	start := ours.at[startRef]
	borrowed, err := c.borrowed(ctx, start, theirs.objects(), branchesOf(ours.at), []string{head, ours.at[ours.sameAs[workRef]]})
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
	var changes []string
	for ref, commit := range want {
		if theirs.at[ref] != commit {
			changes = append(changes, "update "+ref+" "+commit)
		}
	}
	for ref := range theirs.at {
		if strings.HasPrefix(ref, c.kept()) && want[ref] == "" {
			changes = append(changes, "delete "+ref)
		}
	}
	return updateRefs(ctx, c.Folder, changes)
}

// keepNow is keep for a caller that has not read the refs.
func (c Copy) keepNow(ctx context.Context) error {
	theirs, err := refsOf(ctx, c.Folder, c.kept())
	if err != nil {
		return err
	}
	ours, err := refsOf(ctx, c.repository(), "refs/heads", "refs/wallfacer")
	if err != nil {
		return err
	}
	return c.keep(ctx, theirs, ours)
}

// objects returns what the refs are at, which their repository has for certain.
func (r refs) objects() map[string]bool {
	all := map[string]bool{}
	for _, object := range r.at {
		all[object] = true
	}
	return all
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
// directly on. The work is at some commits, of which one can be "", and on the branches of the
// copy. there has commits that the person's repository is known to have.
func (c Copy) borrowed(ctx context.Context, start string, there map[string]bool, branches, work []string) ([]string, error) {
	work = slices.DeleteFunc(slices.Compact(work), func(commit string) bool { return commit == "" })
	heads := slices.Concat(branches, work)
	onlyHere := map[string]bool{}
	ask := func(commits []string) error { // about those of which it is not known yet
		commits = slices.DeleteFunc(commits, func(commit string) bool { return there[commit] || onlyHere[commit] })
		gone, err := missing(ctx, c.Folder, commits)
		maps.Copy(onlyHere, gone)
		return err
	}
	if err := ask(slices.Clone(heads)); err != nil {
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
	out, err := git(ctx, c.repository(), "", append([]string{"rev-list"}, since...)...)
	if err != nil {
		return nil, err
	}
	parents := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		commits := strings.Fields(line)
		parents[commits[0]] = commits[1:]
	}
	if err := ask(slices.Collect(maps.Keys(parents))); err != nil {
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
