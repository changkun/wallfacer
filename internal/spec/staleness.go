// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"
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

// changedInGit returns a ChangedSinceFunc backed by git log over the given
// workspace. For each path it asks whether any commit landed after since,
// matching on commit date (`--since`). Paths that error (no git repo, bad
// pathspec) are treated as unchanged.
func changedInGit(ctx context.Context, ws string) ChangedSinceFunc {
	return func(since time.Time, paths []string) ([]string, error) {
		// updated is date-granular (midnight). Flag only commits on a day
		// strictly after it, so a same-day commit does not perpetually flag a
		// spec and Dismiss (which bumps updated to today) actually clears it.
		threshold := since.AddDate(0, 0, 1)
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

// StaleCandidates returns the candidates of a workspace folder, by the history
// of its repository.
func StaleCandidates(ctx context.Context, folder string) []StaleCandidate {
	tree, err := BuildTree(filepath.Join(folder, "specs"))
	if err != nil {
		return nil // the folder has no specs
	}
	return ScanStaleCandidates(tree, changedInGit(ctx, folder))
}

// DismissStaleCandidates records for every candidate of the folder that it still
// holds, in one commit. It returns how many there were.
func DismissStaleCandidates(ctx context.Context, folder string) int {
	var dismissed []string
	for _, c := range StaleCandidates(ctx, folder) {
		abs := filepath.Join(folder, filepath.FromSlash(c.Path))
		if err := UpdateFrontmatter(abs, map[string]any{"updated": time.Now()}); err != nil {
			slog.Warn("spec: dismiss a stale candidate", "path", c.Path, "err", err)
			continue
		}
		dismissed = append(dismissed, c.Path)
	}
	Commit(ctx, folder, fmt.Sprintf("specs: dismiss %d stale candidate(s)", len(dismissed)), dismissed...)
	return len(dismissed)
}
