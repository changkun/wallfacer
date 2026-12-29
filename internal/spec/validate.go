// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/pkg/dag"
)

// Severity classifies a validation result.
type Severity string

// Severity constants.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Result represents a single validation finding for a spec.
type Result struct {
	Path     string   `json:"path"`     // spec relative path
	Severity Severity `json:"severity"` // error or warning
	Rule     string   `json:"rule"`     // rule identifier (e.g., "required-fields")
	Message  string   `json:"message"`  // human-readable description
}

// validateSpec runs the rules that concern one spec. depends_on and affects are
// looked up below repoRoot; a dependency found in tree, which may be nil, exists
// wherever the specs directory lies. isLeaf says that the spec has no children.
func validateSpec(s *Spec, repoRoot string, isLeaf bool, tree *Tree) []Result {
	var results []Result

	results = append(results, checkRequiredFields(s)...)
	results = append(results, checkValidEnums(s)...)
	results = append(results, checkDateOrdering(s)...)
	results = append(results, checkNoSelfDependency(s)...)
	results = append(results, checkDispatchConsistency(s, isLeaf)...)
	results = append(results, checkDependsOnExist(s, repoRoot, tree)...)
	results = append(results, checkAffectsExist(s, repoRoot)...)
	results = append(results, checkBodyNotEmpty(s)...)

	return results
}

func checkRequiredFields(s *Spec) []Result {
	var results []Result
	if s.Title == "" {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "title is required"})
	}
	if s.Status == "" {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "status is required"})
	}
	if s.Effort == "" {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "effort is required"})
	}
	if s.Created.IsZero() {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "created is required"})
	}
	if s.Updated.IsZero() {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "updated is required"})
	}
	if s.Author == "" {
		results = append(results, Result{s.Path, SeverityError, "required-fields", "author is required"})
	}
	return results
}

func checkValidEnums(s *Spec) []Result {
	var results []Result
	if s.Status != "" && !slices.Contains(ValidStatuses(), s.Status) {
		results = append(results, Result{s.Path, SeverityError, "valid-status",
			fmt.Sprintf("invalid status %q", s.Status)})
	}
	if s.Effort != "" && !slices.Contains(ValidEfforts(), s.Effort) {
		results = append(results, Result{s.Path, SeverityError, "valid-effort",
			fmt.Sprintf("invalid effort %q", s.Effort)})
	}
	return results
}

func checkDateOrdering(s *Spec) []Result {
	if s.Created.IsZero() || s.Updated.IsZero() {
		return nil
	}
	if s.Updated.Before(s.Created.Time) {
		return []Result{{s.Path, SeverityError, "date-ordering",
			"updated date is before created date"}}
	}
	return nil
}

func checkNoSelfDependency(s *Spec) []Result {
	if slices.Contains(s.DependsOn, s.Path) {
		return []Result{{s.Path, SeverityError, "no-self-dependency",
			"spec depends on itself"}}
	}
	return nil
}

func checkDispatchConsistency(s *Spec, isLeaf bool) []Result {
	if !isLeaf && s.DispatchedTaskID != nil {
		return []Result{{s.Path, SeverityError, "dispatch-consistency",
			"non-leaf spec must not have dispatched_task_id"}}
	}
	return nil
}

func checkDependsOnExist(s *Spec, repoRoot string, tree *Tree) []Result {
	if repoRoot == "" {
		return nil
	}
	var results []Result
	for _, dep := range s.DependsOn {
		if tree != nil {
			if _, ok := tree.All[dep]; ok {
				continue
			}
		}
		if _, err := os.Stat(filepath.Join(repoRoot, dep)); err == nil {
			continue
		}
		// A dependency may be an archived spec relocated under specs/.archive/;
		// it is referenced by its logical path but lives at the physical one.
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(ArchivePath(dep)))); err == nil {
			continue
		}
		results = append(results, Result{s.Path, SeverityError, "depends-on-exist",
			fmt.Sprintf("dependency %q does not exist", dep)})
	}
	return results
}

func checkAffectsExist(s *Spec, repoRoot string) []Result {
	if repoRoot == "" {
		return nil
	}
	if s.Status == StatusArchived {
		return nil
	}
	var results []Result
	for _, path := range s.Affects {
		full := filepath.Join(repoRoot, path)
		if _, err := os.Stat(full); err != nil {
			results = append(results, Result{s.Path, SeverityWarning, "affects-exist",
				fmt.Sprintf("affected path %q does not exist", path)})
		}
	}
	return results
}

// CheckDir checks every spec below the directory root, also one whose header cannot be
// read. It fails when one of the directories cannot be.
func CheckDir(root string) (*Tree, []Result, error) {
	tree, err := BuildTree(root)
	if err != nil {
		return nil, nil, err
	}
	results := ValidateTree(tree, filepath.Dir(root))
	for _, err := range tree.Errs {
		file, ok := errors.AsType[*FileError](err)
		if !ok {
			return nil, nil, err
		}
		results = append(results, Result{file.Path, SeverityError, "parse", file.Err.Error()})
	}
	return tree, results, nil
}

// ValidateTree runs all per-spec and cross-spec validation rules on the tree.
func ValidateTree(tree *Tree, repoRoot string) []Result {
	var results []Result

	// Per-spec validation for each node.
	for _, node := range tree.All {
		if node.Value != nil {
			results = append(results, validateSpec(node.Value, repoRoot, node.IsLeaf, tree)...)
		}
	}

	// Cross-spec rules.
	results = append(results, checkDAGAcyclic(tree)...)
	results = append(results, checkOrphanDirectories(tree, repoRoot)...)
	results = append(results, checkStatusConsistency(tree)...)
	results = append(results, checkStalePropagation(tree)...)
	results = append(results, checkArchivedDependencies(tree)...)
	results = append(results, checkUniqueDispatches(tree)...)
	results = append(results, checkAffectsTooBroad(tree)...)

	return results
}

// affectsTooBroadThreshold is the number of other specs a single affects entry
// may overlap before it is flagged as likely too broad. Legitimate for
// umbrella refactors, but usually a smell. Tunable as live data accrues.
const affectsTooBroadThreshold = 20

// checkAffectsTooBroad warns when a single affects entry overlaps more than
// affectsTooBroadThreshold other specs. Stale propagation through such an entry
// would mark a large swath of the tree stale on every touch.
func checkAffectsTooBroad(tree *Tree) []Result {
	idx := affectsToSpecs(tree)
	var results []Result
	for path, node := range tree.All {
		if node.Value == nil || node.Value.Doc || node.Value.Status == StatusArchived {
			continue
		}
		seen := make(map[string]bool, len(node.Value.Affects))
		for _, raw := range node.Value.Affects {
			e := normalizeAffect(raw)
			if e == "" || seen[e] {
				continue
			}
			seen[e] = true
			others := make(map[string]bool)
			for entry, specs := range idx {
				if !affectsOverlap(e, entry) {
					continue
				}
				for _, p := range specs {
					if p != path {
						others[p] = true
					}
				}
			}
			if len(others) > affectsTooBroadThreshold {
				results = append(results, Result{
					Path:     path,
					Severity: SeverityWarning,
					Rule:     "affects-too-broad",
					Message: fmt.Sprintf(
						"affects entry %q overlaps %d other specs — likely too broad for stale propagation",
						raw, len(others)),
				})
			}
		}
	}
	return results
}

// checkDAGAcyclic verifies the depends_on graph has no cycles.
func checkDAGAcyclic(tree *Tree) []Result {
	cycles := dag.DetectCycles(Adjacency(tree))
	var results []Result
	for _, cycle := range cycles {
		results = append(results, Result{
			Path:     cycle[0],
			Severity: SeverityError,
			Rule:     "dag-acyclic",
			Message:  fmt.Sprintf("dependency cycle: %s", strings.Join(cycle, " -> ")),
		})
	}
	return results
}

// checkOrphanDirectories detects subdirectories without matching parent .md files.
// The tree builder already handles orphans by scanning their children, but this
// rule surfaces them as warnings for human attention.
func checkOrphanDirectories(tree *Tree, repoRoot string) []Result {
	if repoRoot == "" {
		return nil
	}

	var results []Result

	// Walk all nodes and check if their parent directory has a matching .md.
	// Paths have the form "specs/track/name.md" (root) or
	// "specs/track/parent/child.md" (nested). Only nested paths can be orphans.
	for path := range tree.All {
		parts := strings.Split(filepath.ToSlash(path), "/")
		if len(parts) < 4 {
			// specs/track/name.md — root level, no orphan possible.
			continue
		}
		// For specs/track/parent/child.md, check that specs/track/parent.md exists.
		parentDir := strings.Join(parts[:len(parts)-1], "/")
		parentMD := parentDir + ".md"
		if _, ok := tree.All[parentMD]; !ok {
			// Check the filesystem too — maybe the .md failed to parse.
			// parentMD already starts with "specs/", so join with repoRoot.
			fullParentMD := filepath.Join(repoRoot, filepath.FromSlash(parentMD))
			if _, err := os.Stat(fullParentMD); err != nil {
				results = append(results, Result{
					Path:     path,
					Severity: SeverityWarning,
					Rule:     "no-orphan-directories",
					Message:  fmt.Sprintf("parent spec %q not found for subdirectory", parentMD),
				})
			}
		}
	}
	return results
}

// checkStatusConsistency warns when a complete non-leaf has incomplete leaves.
// Archived leaves and archived subtrees are treated as below glass and do not
// count as incomplete.
func checkStatusConsistency(tree *Tree) []Result {
	var results []Result
	for _, node := range tree.All {
		if node.IsLeaf || node.Value == nil || node.Value.Status != StatusComplete {
			continue
		}
		if hasIncompleteLeaf(node) {
			results = append(results, Result{
				Path:     node.Value.Path,
				Severity: SeverityWarning,
				Rule:     "status-consistency",
				Message:  "complete non-leaf spec has incomplete leaves in subtree",
			})
		}
	}
	return results
}

func hasIncompleteLeaf(node *Node) bool {
	// Archived subtrees are below glass: neither the archived node itself nor
	// anything beneath it is considered incomplete.
	if node.Value != nil && node.Value.Status == StatusArchived {
		return false
	}
	if node.IsLeaf {
		return node.Value != nil && node.Value.Status != StatusComplete
	}
	return slices.ContainsFunc(node.Children, hasIncompleteLeaf)
}

// checkStalePropagation warns when a stale spec has validated dependents.
// Archived dependents are silent — they are outside the live graph.
func checkStalePropagation(tree *Tree) []Result {
	reverse := dag.ReverseEdges(Adjacency(tree))

	var results []Result
	for path, node := range tree.All {
		if node.Value == nil || node.Value.Status != StatusStale {
			continue
		}
		for _, dependent := range reverse[path] {
			depNode, ok := tree.All[dependent]
			if !ok || depNode.Value == nil {
				continue
			}
			if depNode.Value.Status == StatusArchived {
				continue
			}
			if depNode.Value.Status == StatusValidated {
				results = append(results, Result{
					Path:     dependent,
					Severity: SeverityWarning,
					Rule:     "stale-propagation",
					Message:  fmt.Sprintf("depends on stale spec %q — review needed", path),
				})
			}
		}
	}
	return results
}

// checkArchivedDependencies emits a soft note when a live spec depends on an
// archived one. Advisory only — the edge can stay but likely should be removed
// or documented.
func checkArchivedDependencies(tree *Tree) []Result {
	var results []Result
	for path, node := range tree.All {
		if node.Value == nil || node.Value.Status == StatusArchived {
			continue
		}
		for _, dep := range node.Value.DependsOn {
			depNode, ok := tree.All[dep]
			if !ok || depNode.Value == nil {
				continue
			}
			if depNode.Value.Status != StatusArchived {
				continue
			}
			results = append(results, Result{
				Path:     path,
				Severity: SeverityWarning,
				Rule:     "dependency-is-archived",
				Message: fmt.Sprintf(
					"depends on archived spec %q — consider removing the edge or documenting why it still matters",
					dep),
			})
		}
	}
	return results
}

// checkUniqueDispatches ensures no two specs share the same dispatched_task_id.
func checkUniqueDispatches(tree *Tree) []Result {
	seen := make(map[string]string) // dispatch ID -> first spec path
	var results []Result
	for path, node := range tree.All {
		if node.Value == nil || node.Value.DispatchedTaskID == nil {
			continue
		}
		id := *node.Value.DispatchedTaskID
		if first, ok := seen[id]; ok {
			results = append(results, Result{
				Path:     path,
				Severity: SeverityError,
				Rule:     "unique-dispatches",
				Message:  fmt.Sprintf("dispatched_task_id %q already used by %q", id, first),
			})
		} else {
			seen[id] = path
		}
	}
	return results
}

func checkBodyNotEmpty(s *Spec) []Result {
	if s.Status == StatusVague || s.Status == StatusArchived || s.Status == "" {
		return nil
	}
	if strings.TrimSpace(s.Body) == "" {
		return []Result{{s.Path, SeverityWarning, "body-not-empty",
			"spec beyond vague status should have content"}}
	}
	return nil
}
