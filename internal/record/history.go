// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package record

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/release"
)

// A Change is what came onto a branch in one step: a commit, the commits of one landing, or
// a pull request.
//
//ts:export RecordChange
type Change struct {
	Commit  string    `json:"commit"` // the last one
	Title   string    `json:"title"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
	Commits int       `json:"commits"`
	Pull    int       `json:"pull"`    // the number of the pull request, or 0
	Release string    `json:"release"` // the first that has it, or empty
	// Entries has one record for each task in it, and is empty when nobody says who
	// accepted the change.
	Entries []Entry `json:"entries"`
}

// A Page is a part of the history, the newest change first.
//
//ts:export RecordPage
type Page struct {
	Changes []Change `json:"changes"`
	// Next is where the next page begins, or empty at the end of the history.
	Next string `json:"next"`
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
	perPage  = 50
	atOnce   = 200  // commits that are read in one step
	mostRead = 5000 // before a page ends, however little is on it
	inPull   = 200  // commits of a pull request that are looked at
)

var isCommit = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// Read returns the page of the history of ref, in the repository dir, that begins at the
// commit from, or at the newest one.
func Read(ctx context.Context, dir, ref, from string, only Only) (Page, error) {
	matches, known := filters[only]
	if !known || from != "" && !isCommit.MatchString(from) {
		return Page{}, ErrQuestion
	}
	page := Page{Changes: []Change{}}
	if from == "" {
		from = ref
	}
	for read := 0; from != "" && read < mostRead && len(page.Changes) < perPage; read += atOnce {
		list, err := commits(ctx, dir, atOnce+1, "--first-parent", from)
		if err != nil {
			return Page{}, err
		}
		steps, next := split(list)
		for _, step := range steps {
			if len(page.Changes) == perPage {
				next = step[0].hash
				break
			}
			change, err := describe(ctx, dir, step)
			if err != nil {
				return Page{}, err
			}
			if matches(change) {
				page.Changes = append(page.Changes, change)
			}
		}
		from = next
	}
	page.Next = from
	return page, page.findReleases(ctx, dir)
}

// A Whole is one change with its message and with what it does to the files.
type Whole struct {
	Change
	Text  string `json:"text"` // the message below the title, without the record
	Patch string `json:"patch"`
	Cut   bool   `json:"cut"` // the end of the patch is missing, because it is too long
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
	list, err := commits(ctx, dir, atOnce+1, "--first-parent", hash)
	if err != nil {
		return Whole{}, err
	}
	steps, _ := split(list)
	page := Page{Changes: make([]Change, 1)}
	if page.Changes[0], err = describe(ctx, dir, steps[0]); err != nil {
		return Whole{}, err
	}
	if err := page.findReleases(ctx, dir); err != nil {
		return Whole{}, err
	}
	whole := Whole{Change: page.Changes[0]}
	_, rest, _ := strings.Cut(Without(steps[0][0].message), "\n")
	whole.Text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), whole.Title))
	whole.Patch, whole.Cut, err = patchOf(ctx, dir, steps[0])
	return whole, err
}

// patchOf returns what the commits of a step did together.
func patchOf(ctx context.Context, dir string, step []commit) (patch string, cut bool, err error) {
	last, before := step[0], step[len(step)-1].parents
	if len(before) == 0 { // the first commit of a repository is compared with nothing
		empty, err := cmdexec.Git(dir, "hash-object", "-t", "tree", "--stdin").WithContext(ctx).Output()
		if err != nil {
			return "", false, fmt.Errorf("name the empty tree: %w", err)
		}
		before = []string{strings.TrimSpace(empty)}
	}
	patch, cut, err = gitpatch.Read(ctx, dir, "diff", before[0], last.hash, "--")
	if err != nil {
		return "", false, fmt.Errorf("read what %s changes: %w", last.hash, err)
	}
	return patch, cut, nil
}

type commit struct {
	hash    string
	parents []string
	author  string
	at      time.Time
	message string
	entries []Entry
}

func commits(ctx context.Context, dir string, most int, revs ...string) ([]commit, error) {
	args := append([]string{"log", "-z", "--format=%H%x00%P%x00%an%x00%ct%x00%B", "--max-count=" + strconv.Itoa(most)}, revs...)
	out, err := cmdexec.Git(dir, append(args, "--")...).WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("read the history of %s: %w", dir, err)
	}
	var list []commit
	for f := range slices.Chunk(strings.Split(out, "\x00"), 5) {
		if len(f) < 5 {
			break // what follows the last commit
		}
		seconds, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read the history of %s: %w", dir, err)
		}
		list = append(list, commit{
			hash: strings.TrimSpace(f[0]), parents: strings.Fields(f[1]), author: f[2], at: time.Unix(seconds, 0).UTC(),
			message: strings.TrimSpace(f[4]), entries: In(f[4]),
		})
	}
	return list, nil
}

// split divides commits into the steps in which they came onto the branch. When there may
// be more commits, next is the one that the last step begins with, which is left out.
func split(list []commit) (steps [][]commit, next string) {
	for _, c := range list {
		if n := len(steps); n > 0 && c.goesWith(steps[n-1][0]) {
			steps[n-1] = append(steps[n-1], c)
		} else {
			steps = append(steps, []commit{c})
		}
	}
	if len(list) <= atOnce {
		return steps, ""
	}
	if len(steps) == 1 { // one landing of more commits than are read at once
		return [][]commit{list[:atOnce]}, list[atOnce].hash
	}
	last := len(steps) - 1
	return steps[:last], steps[last][0].hash
}

// goesWith reports whether a commit is an earlier one of the landing that ended with last:
// it names the same task and leaves the rest to that.
func (c commit) goesWith(last commit) bool {
	return len(c.parents) < 2 && len(c.entries) == 1 && c.entries[0].By == "" &&
		len(last.parents) < 2 && len(last.entries) == 1 && last.entries[0].Task == c.entries[0].Task
}

var (
	pullMerged   = regexp.MustCompile(`^Merge pull request #(\d+) from `)
	pullSquashed = regexp.MustCompile(` \(#(\d+)\)$`)
)

// describe returns what one step has brought, the newest commit of it first.
func describe(ctx context.Context, dir string, step []commit) (Change, error) {
	last := step[0]
	title, rest, _ := strings.Cut(last.message, "\n")
	change := Change{Commit: last.hash, Title: title, Author: last.author, At: last.at, Commits: len(step)}
	var entries []Entry
	for _, c := range step {
		entries = append(entries, c.entries...)
	}
	if len(last.parents) > 1 {
		brought, err := commits(ctx, dir, inPull, append([]string{"^" + last.parents[0]}, last.parents[1:]...)...)
		if err != nil {
			return Change{}, err
		}
		change.Commits = len(brought)
		for _, c := range brought {
			entries = append(entries, c.entries...)
		}
	}
	if m := pullMerged.FindStringSubmatch(title); m != nil {
		change.Pull, _ = strconv.Atoi(m[1]) // the expression lets nothing else through
		if named, _, _ := strings.Cut(strings.TrimSpace(rest), "\n"); named != "" {
			change.Title = named // the first line only says that it was merged
		}
	} else if m := pullSquashed.FindStringSubmatch(title); m != nil {
		change.Pull, _ = strconv.Atoi(m[1])
		change.Title = strings.TrimSuffix(title, m[0])
	}
	change.Entries = together(entries)
	return change, nil
}

func (p *Page) findReleases(ctx context.Context, dir string) error {
	hashes := make([]string, len(p.Changes))
	for i, c := range p.Changes {
		hashes[i] = c.Commit
	}
	first, err := release.First(ctx, dir, hashes...)
	if err != nil {
		return err
	}
	for i := range p.Changes {
		p.Changes[i].Release = first[p.Changes[i].Commit]
	}
	return nil
}
