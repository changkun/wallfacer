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
	"time"

	"latere.ai/x/wallfacer/internal/place"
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

// Read returns the history of ref in the folder dir, with at most n releases. A tag with a suffix,
// such as v1.0.0-rc.1, is a try and no release. When versions of several forms
// exist, those that look like the newest tag count.
func Read(ctx context.Context, code place.Place, dir, ref string, n int) (History, error) {
	repo := code.Repository(dir)
	tags, err := versionTags(ctx, repo, ref)
	if err != nil {
		return History{}, err
	}
	h := History{ReleasesTotal: len(tags)}
	if len(tags) > 0 {
		for _, v := range tags[0].version.Next() {
			h.Next = append(h.Next, v.String())
		}
	}
	if h.Waiting, h.WaitingTotal, err = newest(ctx, repo, after(ref, tags)); err != nil {
		return History{}, err
	}
	h.Releases, err = withCommits(ctx, repo, tags, 0, n)
	return h, err
}

// Older returns at most n releases of ref that come after the one of a tag, newest first.
func Older(ctx context.Context, code place.Place, dir, ref, tag string, n int) ([]Release, error) {
	repo := code.Repository(dir)
	tags, err := versionTags(ctx, repo, ref)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tags, func(t versionTag) bool { return t.Tag == tag })
	if i < 0 {
		return nil, fmt.Errorf("%s in %s: %w", tag, dir, ErrNoRelease)
	}
	return withCommits(ctx, repo, tags, i+1, n)
}

// withCommits returns at most n releases with what came with each, beginning with the one at
// from, of all with the highest first.
func withCommits(ctx context.Context, repo place.Repository, tags []versionTag, from, n int) (list []Release, err error) {
	for i := from; i < min(from+n, len(tags)); i++ {
		// A tag on an older line of versions can be made after a newer one, so all
		// lower versions are left out and not only the one before.
		r := tags[i].Release
		if r.Commits, r.Total, err = newest(ctx, repo, withoutLower(tags, i)); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, nil
}

// withoutLower is what came with the tag at i, of all with the highest first.
func withoutLower(tags []versionTag, i int) place.Range {
	came := place.Range{To: tags[i].Commit}
	for _, lower := range tags[i+1:] {
		came.Without = append(came.Without, lower.Commit)
	}
	return came
}

// Any reports whether the repository has had a release, on whatever branch.
func Any(ctx context.Context, code place.Place, dir string) (bool, error) {
	tags, err := versionTags(ctx, code.Repository(dir), "")
	return len(tags) > 0, err
}

// ErrNoRelease is returned for a version that was not released from the branch.
var ErrNoRelease = errors.New("there is no such release")

// Range returns what came with a release, or without a tag what of ref is not released.
func Range(ctx context.Context, code place.Place, dir, ref, tag string) (place.Range, error) {
	tags, err := versionTags(ctx, code.Repository(dir), ref)
	if err != nil {
		return place.Range{}, err
	}
	if tag == "" {
		return after(ref, tags), nil
	}
	i := slices.IndexFunc(tags, func(t versionTag) bool { return t.Tag == tag })
	if i < 0 {
		return place.Range{}, fmt.Errorf("%s in %s: %w", tag, dir, ErrNoRelease)
	}
	return withoutLower(tags, i), nil
}

// after is what of ref is in none of the releases, of all with the highest first.
func after(ref string, tags []versionTag) place.Range {
	if len(tags) == 0 {
		return place.Range{To: ref}
	}
	return place.Range{To: ref, Without: []string{tags[0].Commit}}
}

// First returns, by commit, the first release that has it, for those of the commits that
// are in one. Of several releases it is the one with the fewest commits after it: that is the
// first where versions are made one after the other.
func First(ctx context.Context, code place.Place, dir string, commits ...string) (map[string]string, error) {
	repo := code.Repository(dir)
	tags, err := versionTags(ctx, repo, "")
	if err != nil {
		return nil, err
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Tag
	}
	return repo.TagsWith(ctx, names, commits...)
}

type versionTag struct {
	Release
	version Version
}

// versionTags returns the releases that are part of ref, or all without one, the highest first.
func versionTags(ctx context.Context, repo place.Repository, ref string) ([]versionTag, error) {
	all, err := repo.Tags(ctx, ref)
	if err != nil {
		return nil, err
	}
	var tags []versionTag
	for _, t := range all {
		v, ok := ParseVersion(t.Name)
		if !ok || v.Suffix != "" || len(tags) > 0 && v.Prefix != tags[0].version.Prefix {
			continue
		}
		tags = append(tags, versionTag{Release{Tag: t.Name, Commit: t.Commit, At: t.At}, v})
	}
	slices.SortStableFunc(tags, func(a, b versionTag) int { return compare(b.version, a.version) })
	return tags, nil
}

// commitLimit bounds a list that a person reads. A repository without a release has its
// whole history waiting.
const commitLimit = 500

// newest returns the newest commits of a range, and how many there are in all.
func newest(ctx context.Context, repo place.Repository, of place.Range) (list []Commit, total int, err error) {
	if list, err = Log(ctx, repo, of, commitLimit); err != nil || len(list) < commitLimit {
		return list, len(list), err
	}
	total, err = repo.CountIn(ctx, of)
	return list, total, err
}

// Log returns at most so many commits of a range, as [place.Releases] has them.
func Log(ctx context.Context, repo place.Repository, of place.Range, most int) ([]Commit, error) {
	in, err := repo.CommitsIn(ctx, of, most)
	if err != nil {
		return nil, err
	}
	var list []Commit
	for _, c := range in {
		list = append(list, Commit(c))
	}
	return list, nil
}
