// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/dag"
)

// Stale propagation fans out staleness to specs impacted by an event (a chat
// edit or a task completion) through two complementary channels:
//
//   - Channel 1, depends_on reverse: a spec that explicitly depends on the
//     event source is a direct (single-hop) dependent. Transitive dependents
//     are picked up by the next event in the chain, not cascaded here.
//   - Channel 2, affects overlap: a spec that touches the same files as the
//     event is implicitly coupled even when no depends_on edge was declared.
//
// Results from both channels are unioned, the source is excluded, and archived
// specs never participate (Adjacency prunes them; the affects index skips
// them). SpreadStale then writes status: stale for every legal transition.

// normalizeAffect collapses trailing slashes and OS path separators so that
// "internal/sandbox/" and "internal/sandbox" map to the same key.
func normalizeAffect(e string) string {
	return strings.TrimRight(filepath.ToSlash(e), "/")
}

// affectContains reports whether dir contains path along the path tree, where
// equality counts as containment. Siblings never contain each other.
func affectContains(dir, path string) bool {
	return dir == path || strings.HasPrefix(path, dir+"/")
}

// affectsOverlap reports whether two affects entries overlap: one contains the
// other. The relation is symmetric.
func affectsOverlap(a, b string) bool {
	return affectContains(a, b) || affectContains(b, a)
}

// affectsToSpecs is the reverse affects index: normalized affects entry → the
// set of spec paths that declare it. Archived and doc nodes are excluded, so
// every spec in the index is a live participant.
func affectsToSpecs(tree *Tree) map[string][]string {
	idx := make(map[string][]string)
	for path, node := range tree.All {
		if node.Value == nil || node.Value.Doc {
			continue
		}
		if node.Value.Status == StatusArchived {
			continue
		}
		seen := make(map[string]bool, len(node.Value.Affects))
		for _, e := range node.Value.Affects {
			key := normalizeAffect(e)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			idx[key] = append(idx[key], path)
		}
	}
	return idx
}

// DependsOnImpact returns the direct (single-hop) dependents of source via the
// depends_on graph. Archived specs are pruned by Adjacency. The source itself
// is never included.
func DependsOnImpact(tree *Tree, source string) []string {
	reverse := dag.ReverseEdges(Adjacency(tree))
	var out []string
	for _, dep := range reverse[source] {
		if dep != source {
			out = append(out, dep)
		}
	}
	return out
}

// AffectsImpactFromDiff returns specs whose affects entries contain any of the
// changed files. Used on task done, where the real task diff is available, so
// matching is precise: an entry impacts the spec if it contains a changed file
// (a declared directory or the exact file). The source is excluded.
func AffectsImpactFromDiff(tree *Tree, changedFiles []string, source string) []string {
	idx := affectsToSpecs(tree)
	files := make([]string, 0, len(changedFiles))
	for _, f := range changedFiles {
		if n := normalizeAffect(f); n != "" {
			files = append(files, n)
		}
	}

	impacted := make(map[string]bool)
	for entry, specs := range idx {
		for _, f := range files {
			if affectContains(entry, f) {
				for _, p := range specs {
					if p != source {
						impacted[p] = true
					}
				}
				break
			}
		}
	}
	return setToSorted(impacted)
}

// AffectsImpactFromSpec returns specs whose affects entries overlap the
// source's declared affects. Used on chat edits, where the commit touches
// specs/ only and no code diff exists, so matching is symmetric containment
// against the source's declared affects. The source is excluded.
func AffectsImpactFromSpec(tree *Tree, source string) []string {
	node, ok := tree.All[source]
	if !ok || node.Value == nil {
		return nil
	}
	srcAffects := make([]string, 0, len(node.Value.Affects))
	for _, e := range node.Value.Affects {
		if n := normalizeAffect(e); n != "" {
			srcAffects = append(srcAffects, n)
		}
	}

	idx := affectsToSpecs(tree)
	impacted := make(map[string]bool)
	for entry, specs := range idx {
		for _, sa := range srcAffects {
			if affectsOverlap(sa, entry) {
				for _, p := range specs {
					if p != source {
						impacted[p] = true
					}
				}
				break
			}
		}
	}
	return setToSorted(impacted)
}

// SpreadStale marks the specs of a folder that impact names as stale, and
// returns the paths that it wrote, sorted. Archived specs and those that cannot
// become stale from their status are left alone. A failure is logged: the change
// that has the impact stands without it.
func SpreadStale(folder string, impact func(*Tree) []string) []string {
	defer changing.Lock(folder)()
	return slices.Compact(slices.Sorted(slices.Values(spreadStale(folder, impact).written)))
}

// spreadStale is [SpreadStale] for a caller that holds [changing].
func spreadStale(folder string, impact func(*Tree) []string) Change {
	tree, err := BuildTree(filepath.Join(folder, "specs"))
	if err != nil {
		slog.Warn("spec: mark the dependents stale", "folder", folder, "err", err)
		return Change{folder: folder}
	}
	var turns []turn
	for _, path := range slices.Compact(slices.Sorted(slices.Values(impact(tree)))) {
		node, ok := tree.All[path]
		if !ok || node.Value == nil || node.Value.Status == StatusArchived ||
			StatusMachine.Validate(node.Value.Status, StatusStale) != nil {
			continue
		}
		f := File{Folder: folder, Path: path, Abs: filepath.Join(folder, filepath.FromSlash(path))}
		turns = append(turns, f.with(map[string]any{"status": string(StatusStale)}))
	}
	if len(turns) > broadImpact {
		slog.Warn("spec: one change made many specs stale; their depends_on or affects may be too broad",
			"folder", folder, "count", len(turns))
	}
	return each(folder, turns)
}

// broadImpact is the number of stale specs from which one change is worth a
// warning.
const broadImpact = 20

func setToSorted(set map[string]bool) []string {
	return slices.Sorted(maps.Keys(set))
}
