// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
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
func changedInGit(ctx context.Context, ws string) ChangedSinceFunc {
	return func(updated time.Time, paths []string) ([]string, error) {
		threshold := dayAfter(updated, time.Local)
		var changed []string
		for _, p := range paths {
			out, err := cmdexec.Git(ws, "log",
				"--since="+threshold.Format(time.RFC3339), "-n", "1", "--format=%H",
				"--", filepath.FromSlash(p)).WithContext(ctx).Output()
			if err != nil {
				continue
			}
			if strings.TrimSpace(out) != "" {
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
	threshold := dayAfter(s.Updated.Time, time.Local).Format(time.RFC3339)
	before, err := cmdexec.Git(f.Folder, "log", "--before="+threshold, "-n", "1", "--format=%H").WithContext(ctx).Output()
	if err != nil {
		return "", false, fmt.Errorf("find the last commit before %s: %w", threshold, err)
	}
	from := strings.TrimSpace(before)
	if from == "" {
		if from, err = gitpatch.EmptyTree(ctx, f.Folder); err != nil {
			return "", false, err
		}
	}
	args := []string{from, "HEAD", "--"}
	for _, p := range s.Affects {
		args = append(args, filepath.FromSlash(p))
	}
	if patch, cut, err = gitpatch.Read(ctx, f.Folder, "diff", args...); err != nil {
		return "", false, fmt.Errorf("read what has changed since %s: %w", threshold, err)
	}
	return patch, cut, nil
}

// StaleCandidates returns the candidates of a place, by the history of the workspace folder
// that the specs are about.
func StaleCandidates(ctx context.Context, place Place) []StaleCandidate {
	tree, err := place.Tree()
	if err != nil {
		return nil // there are no specs
	}
	return ScanStaleCandidates(tree, changedInGit(ctx, place.Folder))
}

// DismissStaleCandidates records for every candidate of the place that it still
// holds, in one commit. It returns how many there were.
func DismissStaleCandidates(ctx context.Context, place Place) int {
	candidates := StaleCandidates(ctx, place)
	turns := make([]turn, 0, len(candidates))
	for _, c := range candidates {
		f := File{Place: place, Path: c.Path, Abs: place.File(c.Path)}
		turns = append(turns, f.with(nil))
	}
	defer changing.Lock(place.Folder)()
	dismissed := each(place, turns)
	dismissed.commit(ctx, fmt.Sprintf("specs: dismiss %d stale candidate(s)", len(dismissed.turns)))
	return len(dismissed.turns)
}
