// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package release knows which commits of a repository its users have, and makes
// the tag that gives them the rest.
//
// Git is the only source. A release that somebody makes in a terminal counts like
// one that is made here, and no remote is needed to know what is in it.
package release

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
)

// A Commit is one commit of the branch that releases are made from.
type Commit struct {
	Hash    string    `json:"hash"`
	Parents []string  `json:"parents"`
	Subject string    `json:"subject"`
	Body    string    `json:"body"` // the message below the subject
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
}

// A Release is a version tag, with the commits that came with it.
type Release struct {
	Tag    string    `json:"tag"`
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Commits are the newest 500 of them, and Total is how many there are.
	Commits []Commit `json:"commits"`
	Total   int      `json:"total"`
}

// A History is what was released from a branch and what was not.
type History struct {
	// Waiting are the commits after the newest release, newest first and at most
	// 500 of them. WaitingTotal is how many there are.
	Waiting      []Commit `json:"waiting"`
	WaitingTotal int      `json:"waiting_total"`
	// Releases are the newest ones, newest first, and ReleasesTotal is how many there are.
	Releases      []Release `json:"releases"`
	ReleasesTotal int       `json:"releases_total"`
	// Next are the versions that can follow. It is empty before the first
	// release, because nothing says yet how a version looks here.
	Next []string `json:"next"`
}

// Read returns the history of ref with at most n releases. A tag with a suffix,
// such as v1.0.0-rc.1, is a try and no release. When versions of several forms
// exist, those that look like the newest tag count.
func Read(ctx context.Context, dir, ref string, n int) (History, error) {
	ref, err := commitOf(ctx, dir, ref)
	if err != nil {
		return History{}, err
	}
	tags, err := versionTags(ctx, dir, ref)
	if err != nil {
		return History{}, err
	}
	h := History{ReleasesTotal: len(tags)}
	if len(tags) > 0 {
		for _, v := range tags[0].version.Next() {
			h.Next = append(h.Next, v.String())
		}
	}
	if h.Waiting, h.WaitingTotal, err = newest(ctx, dir, after(ref, tags)...); err != nil {
		return History{}, err
	}
	h.Releases, err = withCommits(ctx, dir, tags, 0, n)
	return h, err
}

// Older returns at most n releases of ref that come after the one of a tag, newest first.
func Older(ctx context.Context, dir, ref, tag string, n int) ([]Release, error) {
	tags, err := versionTags(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tags, func(t versionTag) bool { return t.Tag == tag })
	if i < 0 {
		return nil, fmt.Errorf("%s in %s: %w", tag, dir, ErrNoRelease)
	}
	return withCommits(ctx, dir, tags, i+1, n)
}

// withCommits returns at most n releases with what came with each, beginning with the one at
// from, of all with the highest first.
func withCommits(ctx context.Context, dir string, tags []versionTag, from, n int) (list []Release, err error) {
	for i := from; i < min(from+n, len(tags)); i++ {
		// A tag on an older line of versions can be made after a newer one, so all
		// lower versions are left out and not only the one before.
		r := tags[i].Release
		if r.Commits, r.Total, err = newest(ctx, dir, withoutLower(tags, i)...); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, nil
}

// withoutLower are the revisions of what came with the tag at i, of all with the highest
// first.
func withoutLower(tags []versionTag, i int) []string {
	revs := []string{tags[i].Commit}
	for _, lower := range tags[i+1:] {
		revs = append(revs, "^"+lower.Commit)
	}
	return revs
}

// Any reports whether the repository has had a release, on whatever branch.
func Any(ctx context.Context, dir string) (bool, error) {
	tags, err := listTags(ctx, dir)
	return len(tags) > 0, err
}

// ErrNoRelease is returned for a version that was not released from the branch.
var ErrNoRelease = errors.New("there is no such release")

// Range returns the revisions of what came with a release, or without a tag of what of ref is
// not released: the commit that it ends with, and after that those whose history is left out,
// each with a "^".
func Range(ctx context.Context, dir, ref, tag string) ([]string, error) {
	tags, err := versionTags(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	if tag == "" {
		return after(ref, tags), nil
	}
	i := slices.IndexFunc(tags, func(t versionTag) bool { return t.Tag == tag })
	if i < 0 {
		return nil, fmt.Errorf("%s in %s: %w", tag, dir, ErrNoRelease)
	}
	return withoutLower(tags, i), nil
}

// after are the revisions of what of ref is in none of the releases, of all with the highest
// first.
func after(ref string, tags []versionTag) []string {
	if len(tags) == 0 {
		return []string{ref}
	}
	return []string{ref, "^" + tags[0].Commit}
}

// First returns, by commit, the first release that has it, for those of the commits that
// are in one. Of several releases it is the one with the fewest commits after it: that is the
// first where versions are made one after the other.
func First(ctx context.Context, dir string, commits ...string) (map[string]string, error) {
	first := map[string]string{}
	tags, err := listTags(ctx, dir)
	if err != nil || len(tags) == 0 || len(commits) == 0 {
		return first, err
	}
	args := []string{"name-rev", "--name-only"}
	for _, t := range tags {
		args = append(args, "--refs=refs/tags/"+t.Tag)
	}
	out, err := gitpast.AskWith(ctx, dir, tagRefs, append(args, commits...)...)
	if err != nil {
		return nil, fmt.Errorf("find the releases of commits in %s: %w", dir, err)
	}
	for i, name := range strings.Split(out, "\n") {
		// The tag, and the way from it to the commit: tags/v1.2.0~3^2~1.
		tag, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(name), "tags/"), "~")
		tag, _, _ = strings.Cut(tag, "^")
		if tag != "" && tag != "undefined" && i < len(commits) {
			first[commits[i]] = tag
		}
	}
	return first, nil
}

type versionTag struct {
	Release
	version Version
}

// versionTags returns the releases that are part of ref, the highest first.
func versionTags(ctx context.Context, dir, ref string) ([]versionTag, error) {
	commit, err := commitOf(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	return listTags(ctx, dir, "--merged="+commit)
}

const tagRefs = "refs/tags"

// commitOf returns the commit that a ref is at now. What git says about that can be kept.
func commitOf(ctx context.Context, dir, ref string) (string, error) {
	if gitref.IsHash(ref) {
		return ref, nil
	}
	commit, err := gitref.Tip(ctx, dir, ref)
	if err != nil {
		return "", err
	}
	if commit == "" {
		return "", fmt.Errorf("%s has no commit at %s", dir, ref)
	}
	return commit, nil
}

func listTags(ctx context.Context, dir string, filter ...string) ([]versionTag, error) {
	// An annotated tag is an object of its own; *objectname is its commit.
	const format = "%(refname:strip=2)%00%(objectname)%00%(*objectname)%00%(creatordate:unix)"
	out, err := gitpast.AskWith(ctx, dir, tagRefs, slices.Concat([]string{"for-each-ref", "--sort=-creatordate", "--format=" + format}, filter, []string{tagRefs})...)
	if err != nil {
		return nil, fmt.Errorf("list the tags of %s: %w", dir, err)
	}
	var tags []versionTag
	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimSpace(line), "\x00")
		if len(fields) != 4 {
			continue
		}
		v, ok := ParseVersion(fields[0])
		if !ok || v.Suffix != "" || len(tags) > 0 && v.Prefix != tags[0].version.Prefix {
			continue
		}
		commit := fields[2]
		if commit == "" {
			commit = fields[1]
		}
		tags = append(tags, versionTag{Release{Tag: fields[0], Commit: commit, At: unix(fields[3])}, v})
	}
	slices.SortStableFunc(tags, func(a, b versionTag) int { return compare(b.version, a.version) })
	return tags, nil
}

// commitLimit bounds a list that a person reads. A repository without a release has its
// whole history waiting.
const commitLimit = 500

// newest returns the newest commits of the revisions, and how many there are in all.
func newest(ctx context.Context, dir string, revs ...string) (list []Commit, total int, err error) {
	if list, err = Log(ctx, dir, commitLimit, revs...); err != nil || len(list) < commitLimit {
		return list, len(list), err
	}
	total, err = count(ctx, dir, revs...)
	return list, total, err
}

// Log returns at most so many commits of the revisions, the newest first. What a merge has
// brought follows on it, before the older commits of the line that it is on. The revisions are
// commits by their hashes, one that is left out with a "^" before it.
func Log(ctx context.Context, dir string, most int, revs ...string) ([]Commit, error) {
	if len(revs) == 1 { // git looks at everything it may list before it knows this order
		older, err := gitpast.Ask(ctx, dir, "rev-list", "--first-parent", "--skip="+strconv.Itoa(most), "--max-count=1", revs[0], "--")
		if err != nil {
			return nil, fmt.Errorf("list the commits of %s: %w", dir, err)
		}
		if older = strings.TrimSpace(older); older != "" {
			revs = []string{revs[0], "^" + older}
		}
	}
	args := append([]string{"log", "-z", "--topo-order", "--format=%H%x00%P%x00%ct%x00%an%x00%s%x00%b", "--max-count=" + strconv.Itoa(most)}, revs...)
	out, err := gitpast.Ask(ctx, dir, append(args, "--")...)
	if err != nil {
		return nil, fmt.Errorf("list the commits of %s: %w", dir, err)
	}
	var list []Commit
	for f := range slices.Chunk(strings.Split(out, "\x00"), 6) {
		if len(f) < 6 {
			break // what follows the last commit
		}
		list = append(list, Commit{Hash: strings.TrimSpace(f[0]), Parents: strings.Fields(f[1]), At: unix(f[2]), Author: f[3], Subject: f[4], Body: strings.TrimSpace(f[5])})
	}
	return list, nil
}

func count(ctx context.Context, dir string, revs ...string) (int, error) {
	out, err := gitpast.Ask(ctx, dir, append(append([]string{"rev-list", "--count"}, revs...), "--")...)
	if err != nil {
		return 0, fmt.Errorf("count the commits of %s: %w", dir, err)
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

func unix(s string) time.Time {
	seconds, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
