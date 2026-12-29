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

	"latere.ai/x/pkg/cmdexec"
)

// A Commit is one commit of the branch that releases are made from.
type Commit struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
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
	// Course is when they came, or before the first release what came in the last 30 days.
	Course Course `json:"course"`
	// Releases are the newest ones, newest first.
	Releases []Release `json:"releases"`
	// Next are the versions that can follow. It is empty before the first
	// release, because nothing says yet how a version looks here.
	Next []string `json:"next"`
}

// Read returns the history of ref with at most n releases. A tag with a suffix,
// such as v1.0.0-rc.1, is a try and no release. When versions of several forms
// exist, those that look like the newest tag count.
func Read(ctx context.Context, dir, ref string, n int) (History, error) {
	tags, err := versionTags(ctx, dir, ref)
	if err != nil {
		return History{}, err
	}
	var h History
	waiting := []string{ref}
	if len(tags) > 0 {
		waiting = append(waiting, "^"+tags[0].Commit)
		for _, v := range tags[0].version.Next() {
			h.Next = append(h.Next, v.String())
		}
	}
	now := time.Now()
	since := now.AddDate(0, 0, -recentDays)
	if len(tags) > 0 {
		since = tags[0].At
	}
	if h.Waiting, err = commits(ctx, dir, courseLimit, waiting...); err != nil {
		return History{}, err
	}
	h.Course = CourseOf(h.Waiting, since, now, len(tags) > 0)
	if h.Waiting, h.WaitingTotal, err = shown(ctx, dir, h.Waiting, courseLimit, waiting...); err != nil {
		return History{}, err
	}
	for i, tag := range tags[:min(n, len(tags))] {
		// A tag on an older line of versions can be made after a newer one, so all
		// lower versions are left out and not only the one before.
		revs := withoutLower(tags, i)
		if tag.Commits, err = commits(ctx, dir, commitLimit, revs...); err != nil {
			return History{}, err
		}
		if tag.Commits, tag.Total, err = shown(ctx, dir, tag.Commits, commitLimit, revs...); err != nil {
			return History{}, err
		}
		h.Releases = append(h.Releases, tag.Release)
	}
	return h, nil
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

// Commits returns at most the newest n commits that came with a release, or without one
// those of ref that are not released.
func Commits(ctx context.Context, dir, ref, tag string, n int) ([]Commit, error) {
	tags, err := versionTags(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	if tag != "" {
		i := slices.IndexFunc(tags, func(t versionTag) bool { return t.Tag == tag })
		if i < 0 {
			return nil, fmt.Errorf("%s in %s: %w", tag, dir, ErrNoRelease)
		}
		return commits(ctx, dir, n, withoutLower(tags, i)...)
	}
	waiting := []string{ref}
	if len(tags) > 0 {
		waiting = append(waiting, "^"+tags[0].Commit)
	}
	return commits(ctx, dir, n, waiting...)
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
	out, err := cmdexec.Git(dir, append(args, commits...)...).WithContext(ctx).Output()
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
	return listTags(ctx, dir, "--merged="+ref)
}

func listTags(ctx context.Context, dir string, filter ...string) ([]versionTag, error) {
	// An annotated tag is an object of its own; *objectname is its commit.
	const format = "%(refname:strip=2)%00%(objectname)%00%(*objectname)%00%(creatordate:unix)"
	out, err := cmdexec.Git(dir, append(append([]string{"for-each-ref", "--sort=-creatordate", "--format=" + format}, filter...), "refs/tags")...).WithContext(ctx).Output()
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

const (
	// commitLimit bounds a list that a person reads. A repository without a release has its
	// whole history waiting.
	commitLimit = 500
	// courseLimit bounds the commits whose course is drawn.
	courseLimit = 5000
	// recentDays is how far back the course of a branch without a release goes.
	recentDays = 30
)

// shown keeps of a list, which was read with a limit, what a person reads, and counts the
// whole of it.
func shown(ctx context.Context, dir string, list []Commit, limit int, revs ...string) (first []Commit, total int, err error) {
	total = len(list)
	if total == limit {
		if total, err = count(ctx, dir, revs...); err != nil {
			return nil, 0, err
		}
	}
	return list[:min(len(list), commitLimit)], total, nil
}

func commits(ctx context.Context, dir string, most int, revs ...string) ([]Commit, error) {
	args := append([]string{"log", "--format=%H%x00%ct%x00%an%x00%s", "--max-count=" + strconv.Itoa(most)}, revs...)
	out, err := cmdexec.Git(dir, append(args, "--")...).WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list the commits of %s: %w", dir, err)
	}
	var list []Commit
	for line := range strings.Lines(out) {
		fields := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 4)
		if len(fields) == 4 {
			list = append(list, Commit{Hash: fields[0], At: unix(fields[1]), Author: fields[2], Subject: fields[3]})
		}
	}
	return list, nil
}

func count(ctx context.Context, dir string, revs ...string) (int, error) {
	out, err := cmdexec.Git(dir, append(append([]string{"rev-list", "--count"}, revs...), "--")...).WithContext(ctx).Output()
	if err != nil {
		return 0, fmt.Errorf("count the commits of %s: %w", dir, err)
	}
	return strconv.Atoi(out)
}

func unix(s string) time.Time {
	seconds, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}
