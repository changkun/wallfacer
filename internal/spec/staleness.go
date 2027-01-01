// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/place"
)

// StaleCandidate flags a complete spec whose affects files changed since the
// spec was last updated. It is advisory: surfaced in the explorer for a human
// to accept (mark stale) or dismiss. No status is mutated automatically.
//
//ts:export SpecStaleCandidate
type StaleCandidate struct {
	Path   string   `json:"path"`   // spec tree path
	Files  []string `json:"files"`  // affects paths that changed since updated
	Reason string   `json:"reason"` // human-readable summary
}

// ChangedSinceFunc reports which of the given paths had commits after since.
// The handler implements it via git log; tests inject a deterministic stub.
type ChangedSinceFunc func(since time.Time, paths []string) ([]string, error)

// ScanStaleCandidates flags every non-archived complete spec whose affects
// paths changed since its updated date. Archived, doc, and non-complete specs
// are skipped, as are complete specs with no affects. The scan never mutates
// status — it only surfaces candidates. Results are sorted by path.
func ScanStaleCandidates(tree *Tree, changedSince ChangedSinceFunc) []StaleCandidate {
	var out []StaleCandidate
	for path, node := range tree.All {
		s := node.Value
		if s == nil || s.Doc || s.Status != StatusComplete || len(s.Affects) == 0 {
			continue
		}
		changed, err := changedSince(s.Updated.Time, s.Affects)
		if err != nil || len(changed) == 0 {
			continue
		}
		out = append(out, StaleCandidate{
			Path:   path,
			Files:  changed,
			Reason: fmt.Sprintf("%d affects path(s) changed since %s", len(changed), s.Updated.Format(time.DateOnly)),
		})
	}
	slices.SortFunc(out, func(a, b StaleCandidate) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

// changedInGit answers from the history of the workspace. A path that git cannot
// answer for counts as unchanged.
func changedInGit(ctx context.Context, folder place.Repository) ChangedSinceFunc {
	return func(updated time.Time, paths []string) ([]string, error) {
		threshold := dayAfter(updated, time.Local)
		var changed []string
		for _, p := range paths {
			if commits, err := folder.Log(ctx, place.Which{After: threshold, Path: p, Most: 1}); err == nil && len(commits) > 0 {
				changed = append(changed, p)
			}
		}
		return changed, nil
	}
}

// dayAfter returns when the day after date begins in loc. A spec holds the day of
// its last update and not the hour, as it was where the server runs. A change of
// the same day can belong to that update, and to dismiss a candidate sets the day
// to today, so only later days count.
func dayAfter(date time.Time, loc *time.Location) time.Time {
	y, m, d := date.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, loc)
}

// ChangesSince returns what has changed in the files that the spec affects since it was last
// updated, as one patch. cut is true when that is longer than anybody reads.
func (f File) ChangesSince(ctx context.Context) (patch string, cut bool, err error) {
	s, err := f.Read()
	if err != nil {
		return "", false, err
	}
	if len(s.Affects) == 0 {
		return "", false, nil // without a path, git compares all files
	}
	folder, threshold := f.Code.Repository(f.Folder), dayAfter(s.Updated.Time, time.Local)
	last, err := folder.Log(ctx, place.Which{Before: threshold, Most: 1})
	if err != nil {
		return "", false, fmt.Errorf("find the last commit before %s: %w", threshold, err)
	}
	from := ""
	if len(last) > 0 {
		from = last[0].Hash
	}
	changed, err := folder.Compare(ctx, from, "HEAD", s.Affects...)
	if err != nil {
		return "", false, fmt.Errorf("read what has changed since %s: %w", threshold, err)
	}
	return changed.Patch, changed.Cut, nil
}

// StaleCandidates returns the candidates of a place, by the history of the workspace folder
// that the specs are about.
func StaleCandidates(ctx context.Context, in Place) []StaleCandidate {
	tree, err := in.Tree()
	if err != nil {
		return nil // there are no specs
	}
	return ScanStaleCandidates(tree, changedInGit(ctx, in.Code.Repository(in.Folder)))
}

// DismissStaleCandidates records for every candidate of the place that it still
// holds, in one commit. It returns how many there were.
func DismissStaleCandidates(ctx context.Context, in Place) int {
	candidates := StaleCandidates(ctx, in)
	turns := make([]turn, 0, len(candidates))
	for _, c := range candidates {
		f := File{Place: in, Path: c.Path, Abs: in.File(c.Path)}
		turns = append(turns, f.with(nil))
	}
	defer changing.Lock(in.Folder)()
	dismissed := each(in, turns)
	dismissed.commit(ctx, fmt.Sprintf("specs: dismiss %d stale candidate(s)", len(dismissed.turns)))
	return len(dismissed.turns)
}
