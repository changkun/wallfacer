// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"

	"github.com/google/uuid"
)

// Why a spec cannot become a task.
var (
	ErrArchived     = errors.New("the spec is archived")
	ErrComplete     = errors.New("the spec is complete")
	ErrNotValidated = errors.New("the spec is not validated")
	ErrDispatched   = errors.New("the spec has a task")
	ErrNotFound     = errors.New("the spec does not exist")
	ErrNoLeaves     = errors.New("nothing below the spec can be dispatched")
)

// CheckDispatch returns why the spec cannot become a task, or nil. withParent
// says that a validated parent is dispatched as a whole, which includes the
// drafts below it.
func (s *Spec) CheckDispatch(withParent bool) error {
	switch {
	case s.Status == StatusArchived:
		return ErrArchived
	case s.Status == StatusComplete:
		return ErrComplete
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
	// leaves, which may be drafts. It says nothing of a dependency that does not exist, for
	// which dispatching is refused: the person learns of it then, by name.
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

// A DispatchPlan says what becomes a task when some specs are dispatched.
type DispatchPlan struct {
	Specs []PlannedSpec
	// Promote are the drafted parents between a dispatched parent and its
	// leaves. They become validated.
	Promote []File
	Refused []Refusal
	// Whole is set when a parent is dispatched with everything below it. Such a
	// plan is carried out only when nothing is refused.
	Whole bool

	linked []Change // by Link
}

// A PlannedSpec is a spec that becomes the task TaskID.
type PlannedSpec struct {
	File   File
	Spec   *Spec
	TaskID uuid.UUID
	// WaitsFor are the tasks of the dependencies that are not settled.
	WaitsFor []string
}

// A Refusal is a spec that cannot be dispatched, or taken back.
type Refusal struct {
	Path string
	Err  error
}

// PlanDispatch looks up the specs at the given paths in folders and decides what becomes a
// task. A parent stands for the leaves below it. What they depend on can be in any folder of
// the workspace, and one that names something else is refused. Nothing is changed.
func PlanDispatch(folders, workspace, paths []string) DispatchPlan {
	var plan DispatchPlan
	planned := map[string]bool{}
	add := func(path string, withParent bool) {
		if planned[path] {
			return
		}
		planned[path] = true
		p, err := planSpec(folders, workspace, path, withParent)
		if err != nil {
			plan.Refused = append(plan.Refused, Refusal{path, err})
			return
		}
		plan.Specs = append(plan.Specs, p)
	}
	for _, path := range paths {
		f, found := Find(folders, path)
		if !found || IsLeafPath(f.Abs) {
			add(path, false)
			continue
		}
		plan.Whole = true
		leaves, drafts, err := f.dispatchableBelow(workspace)
		if err != nil {
			plan.Refused = append(plan.Refused, Refusal{path, err})
			continue
		}
		for _, leaf := range leaves {
			add(leaf, true)
		}
		for _, draft := range drafts {
			if d, found := Find(folders, draft); found && !slices.Contains(plan.Promote, d) {
				plan.Promote = append(plan.Promote, d)
			}
		}
	}
	plan.linkDependencies(workspace)
	return plan
}

func planSpec(folders, workspace []string, path string, withParent bool) (PlannedSpec, error) {
	f, found := Find(folders, path)
	if !found {
		return PlannedSpec{}, ErrNotFound
	}
	s, err := f.Read()
	if err != nil {
		return PlannedSpec{}, err
	}
	if err := cmp.Or(s.CheckDispatch(withParent), f.checkDependencies(workspace, s)); err != nil {
		return PlannedSpec{}, err
	}
	return PlannedSpec{File: f, Spec: s, TaskID: uuid.New()}, nil
}

// dispatchableBelow returns the paths of the leaves below a validated parent, and
// of its parents that are drafts.
func (f File) dispatchableBelow(workspace []string) (leaves, drafts []string, err error) {
	s, err := f.Read()
	if err != nil {
		return nil, nil, err
	}
	if s.Status != StatusValidated {
		return nil, nil, ErrNotValidated
	}
	if err := f.checkDependencies(workspace, s); err != nil {
		return nil, nil, err
	}
	tree, err := BuildTree(filepath.Join(f.Folder, "specs"))
	if err != nil {
		return nil, nil, err
	}
	leafNodes, parents := SubtreeSpecs(tree, f.Path)
	if len(leafNodes) == 0 {
		return nil, nil, ErrNoLeaves
	}
	for _, n := range leafNodes {
		leaves = append(leaves, n.Key)
	}
	for _, n := range parents {
		if n.Value.Status == StatusDrafted {
			drafts = append(drafts, n.Key)
		}
	}
	return leaves, drafts, nil
}

// linkDependencies fills in the tasks that each planned spec waits for: those of
// the same plan and those that are on the board. An open dependency without a
// task holds nothing up; the tree names it in [Readiness].
func (p *DispatchPlan) linkDependencies(workspace []string) {
	taskOf := map[string]string{} // by where the file of the spec is
	for _, s := range p.Specs {
		taskOf[s.File.Abs] = s.TaskID.String()
	}
	for i, s := range p.Specs {
		for _, named := range s.Spec.DependsOn {
			dep, _ := s.File.dependency(workspace, named)
			if id := cmp.Or(taskOf[dep.Abs], dep.openTask()); id != "" {
				p.Specs[i].WaitsFor = append(p.Specs[i].WaitsFor, id)
			}
		}
	}
}

// openTask returns the task that stands for a dependency, or "" when there is none or nothing
// has to wait for it. The task of a spec that is outside of the workspace is on another board.
func (f File) openTask() string {
	if f.Folder == "" {
		return ""
	}
	dep, err := f.Read()
	if err != nil || dep.Settled() || dep.DispatchedTaskID == nil {
		return ""
	}
	return *dep.DispatchedTaskID
}

// Link writes the tasks into the planned specs and validates the drafts. Every
// file is written or none is. undo gives the specs their old content back.
func (p *DispatchPlan) Link() (undo func() error, err error) {
	var backs []Change
	undo = func() error {
		var errs []error
		for _, back := range backs {
			errs = append(errs, back.make())
		}
		return errors.Join(errs...)
	}
	for _, c := range p.changes() {
		back, err := c.back()
		if err == nil {
			err = c.make()
		}
		if err != nil {
			return nil, errors.Join(err, undo())
		}
		backs, p.linked = append(backs, back), append(p.linked, c)
	}
	return undo, nil
}

// changes returns what the plan does to the specs, one change for each folder.
func (p *DispatchPlan) changes() []Change {
	byFolder := map[string]Change{}
	add := func(f File, fields map[string]any) {
		c := byFolder[f.Folder]
		byFolder[f.Folder] = Change{folder: f.Folder, turns: append(c.turns, f.with(fields))}
	}
	for _, s := range p.Specs {
		add(s.File, map[string]any{"dispatched_task_id": s.TaskID.String(), "status": string(StatusValidated)})
	}
	for _, f := range p.Promote {
		add(f, map[string]any{"status": string(StatusValidated)})
	}
	return slices.Collect(maps.Values(byFolder))
}

// Commit commits what Link wrote.
func (p *DispatchPlan) Commit(ctx context.Context) { CommitAll(ctx, p.linked, "dispatch") }

// Unlink takes the task out of a dispatched spec. The caller commits, with [CommitAll].
func (f File) Unlink() (Change, error) {
	c := Change{folder: f.Folder, turns: []turn{f.with(map[string]any{"dispatched_task_id": nil, "status": string(StatusValidated)})}}
	return c, c.make()
}
