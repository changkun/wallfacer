// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package record

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/release"
)

// A Change is what came onto a branch as one thing: a commit, the commits of one landing, or
// a pull request.
//
//ts:export RecordChange
type Change struct {
	Commit string `json:"commit"` // the last one
	// CameWith is the commit of the branch itself that has it: Commit, or the merge that has
	// brought it.
	CameWith string    `json:"came_with"`
	Title    string    `json:"title"`
	Author   string    `json:"author"`
	At       time.Time `json:"at"`
	Commits  int       `json:"commits"`
	Pull     int       `json:"pull"` // the number of the pull request, or 0
	// Kind is what the commits say they are: a feature when one of them is, or else what the
	// last one says. Breaking is true when one of them says that others have to follow.
	Kind     string `json:"kind"`
	Breaking bool   `json:"breaking"`
	// Entries has one record for each task in it, and is empty when nobody says who
	// accepted the change.
	Entries []Entry `json:"entries"`
	// Hashes are all its commits, the newest first.
	Hashes []string `json:"-"`
}

// A Page is a part of the history, the newest change first.
type Page struct {
	Changes []Change
	// Next is where the next page begins, or empty at the end of the history.
	Next string
}

// Only is what the changes on a page have in common.
//
//ts:export RecordOnly
type Only string

// What a person can look for. Empty is everything.
const (
	OnlyAutomation Only = "automation" // no person has accepted it
	OnlyUntested   Only = "untested"
	OnlyExcept     Only = "except" // a rule did not count for it
	OnlyUnsaid     Only = "unsaid" // it has no record
)

var filters = map[Only]func(Change) bool{
	"":             func(Change) bool { return true },
	OnlyAutomation: func(c Change) bool { return c.some(func(e Entry) bool { return e.By == Automation }) },
	OnlyUntested:   func(c Change) bool { return c.some(func(e Entry) bool { return e.Tested == "" }) },
	OnlyExcept:     func(c Change) bool { return c.some(func(e Entry) bool { return len(e.Except) > 0 }) },
	OnlyUnsaid:     func(c Change) bool { return len(c.Entries) == 0 },
}

func (c Change) some(is func(Entry) bool) bool { return slices.ContainsFunc(c.Entries, is) }

// ErrQuestion is returned for a page that cannot be asked for.
var ErrQuestion = errors.New("there is no such page")

const (
	perPage  = 100
	atOnce   = 500  // commits that are read in one step
	mostRead = 5000 // before a page ends, however little is on it
)

var isCommit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// A Question asks for a page of the history of a branch.
type Question struct {
	// From is the commit of the branch that the page begins with, and Without are revisions
	// that leave out what is older, each with a "^".
	From    string
	Without []string
	Only    Only
	// Landings are the ones that are known here, for commits that no record holds together.
	Landings []Landing
}

// Read returns a page of the history of the repository dir.
func Read(ctx context.Context, dir string, q Question) (Page, error) {
	matches, known := filters[q.Only]
	if !known || !isCommit.MatchString(q.From) {
		return Page{}, ErrQuestion
	}
	page := Page{Changes: []Change{}}
	from := q.From
	for read := 0; from != "" && read < mostRead && len(page.Changes) < perPage; read += atOnce {
		list, err := release.Log(ctx, dir, atOnce, append([]string{from}, q.Without...)...)
		if err != nil {
			return Page{}, err
		}
		changes, next := Changes(list, len(list) < atOnce, q.Landings)
		for i, c := range changes {
			// A page begins with a commit of the branch, so what came with one stays together.
			if len(page.Changes) >= perPage && c.CameWith != changes[i-1].CameWith {
				next = c.CameWith
				break
			}
			if matches(c) {
				page.Changes = append(page.Changes, c)
			}
		}
		from = next
	}
	page.Next = from
	return page, nil
}

// A Whole is one change with its message and with what it does to the files.
type Whole struct {
	Change
	Release string `json:"release"` // the first that has it, or empty
	Text    string `json:"text"`    // the message below the title, without the record
	Patch   string `json:"patch"`
	Cut     bool   `json:"cut"` // the end of the patch is missing, because it is too long
}

// ErrNoCommit is returned for a commit that the repository does not have.
var ErrNoCommit = errors.New("there is no such commit")

// Of returns the change that ended with a commit of the repository dir.
func Of(ctx context.Context, dir, hash string) (Whole, error) {
	if !isCommit.MatchString(hash) {
		return Whole{}, ErrNoCommit
	}
	if err := cmdexec.Git(dir, "cat-file", "-e", hash+"^{commit}").WithContext(ctx).Run(); err != nil {
		return Whole{}, fmt.Errorf("%w: %w", ErrNoCommit, err)
	}
	list, err := release.Log(ctx, dir, atOnce, hash)
	if err != nil {
		return Whole{}, err
	}
	last := stepsOf(list, nil)[0]
	releases, err := release.First(ctx, dir, hash)
	if err != nil {
		return Whole{}, err
	}
	whole := Whole{Change: last.describe(), Release: releases[hash]}
	_, text, _ := strings.Cut(Without(messageOf(last.commits[0])), "\n")
	whole.Text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), whole.Title))
	whole.Patch, whole.Cut, err = patchOf(ctx, dir, last)
	return whole, err
}

// patchOf returns what the commits of a step did together.
func patchOf(ctx context.Context, dir string, s step) (patch string, cut bool, err error) {
	before := s.before()
	if before == "" { // the first commit of a repository is compared with nothing
		empty, err := cmdexec.Git(dir, "hash-object", "-t", "tree", "--stdin").WithContext(ctx).Output()
		if err != nil {
			return "", false, fmt.Errorf("name the empty tree: %w", err)
		}
		before = strings.TrimSpace(empty)
	}
	last := s.commits[0].Hash
	patch, cut, err = gitpatch.Read(ctx, dir, "diff", before, last, "--")
	if err != nil {
		return "", false, fmt.Errorf("read what %s changes: %w", last, err)
	}
	return patch, cut, nil
}
