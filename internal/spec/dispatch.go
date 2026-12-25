// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"slices"
)

// Why a spec cannot become a task.
var (
	ErrArchived     = errors.New("the spec is archived")
	ErrNotValidated = errors.New("the spec is not validated")
	ErrDispatched   = errors.New("the spec has a task")
)

// CheckDispatch returns why the spec cannot become a task, or nil. withParent
// says that a validated parent is dispatched as a whole, which includes the
// drafts below it.
func (s *Spec) CheckDispatch(withParent bool) error {
	switch {
	case s.Status == StatusArchived:
		return ErrArchived
	case s.Status != StatusValidated && (!withParent || s.Status != StatusDrafted):
		return ErrNotValidated
	case s.DispatchedTaskID != nil:
		return ErrDispatched
	}
	return nil
}

// Settled reports whether nothing that depends on the spec has to wait for it.
func (s *Spec) Settled() bool {
	return s.Status == StatusComplete || s.Status == StatusArchived
}

// Readiness says whether a spec can be sent to the board now.
type Readiness struct {
	// Dispatchable is set when dispatching the spec is accepted: for a leaf when
	// it is validated and has no task, for a parent when that holds for its
	// leaves, which may be drafts.
	Dispatchable bool `json:"dispatchable"`
	// BlockedBy are the dependencies that are open and have no task. The task of
	// a dispatched spec does not wait for these. It waits for a dependency that
	// has a task.
	BlockedBy []string `json:"blocked_by"`
}

// Readiness returns the readiness of a node of the tree.
func (t *Tree) Readiness(n *Node) Readiness {
	if n.IsLeaf {
		return Readiness{Dispatchable: n.Value.CheckDispatch(false) == nil, BlockedBy: t.openDependencies(n)}
	}
	leaves, _ := SubtreeSpecs(t, n.Key)
	stuck := func(leaf *Node) bool { return leaf.Value.CheckDispatch(true) != nil }
	return Readiness{
		Dispatchable: n.Value.Status == StatusValidated && len(leaves) > 0 && !slices.ContainsFunc(leaves, stuck),
		BlockedBy:    t.openDependencies(append(leaves, n)...),
	}
}

// openDependencies returns what the nodes depend on, apart from each other, that
// is neither settled nor on the board. A dependency that is not in the tree is
// left out, as it is when a spec is dispatched.
func (t *Tree) openDependencies(nodes ...*Node) []string {
	open := []string{}
	for _, n := range nodes {
		for _, path := range n.Value.DependsOn {
			dep, found := t.All[path]
			if !found || dep.Value == nil || dep.Value.Settled() || dep.Value.DispatchedTaskID != nil {
				continue
			}
			if !slices.Contains(nodes, dep) && !slices.Contains(open, path) {
				open = append(open, path)
			}
		}
	}
	return open
}
