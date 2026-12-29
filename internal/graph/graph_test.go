// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package graph

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	t1 = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	t2 = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	t3 = uuid.MustParse("33333333-3333-3333-3333-333333333333")
	t4 = uuid.MustParse("44444444-4444-4444-4444-444444444444")
)

// fixture builds a representative spec tree + task list exercising all four
// edge kinds and the blocked set.
//
//	spec:parent (validated, non-leaf)
//	  ├─containment─ spec:childA (validated leaf, undispatched)
//	  └─containment─ spec:childB (validated leaf, dispatched->t1)
//	  spec_dep: childA -> childB
//	  dispatch: childB -> task:t1 (in_progress)
//	  task_dep: t1 -> t2 (backlog, blocked since t1 not done)
//	  task:t3 (backlog, no deps)
func fixture() ([]spec.NodeResponse, []store.Task) {
	specs := []spec.NodeResponse{
		{
			Path:     "specs/x/parent.md",
			Children: []string{"specs/x/parent/childA.md", "specs/x/parent/childB.md"},
			IsLeaf:   false,
			Spec:     spec.Spec{Title: "Parent", Status: spec.StatusValidated},
		},
		{
			Path:   "specs/x/parent/childA.md",
			IsLeaf: true,
			Spec:   spec.Spec{Title: "Child A", Status: spec.StatusValidated},
		},
		{
			Path:   "specs/x/parent/childB.md",
			IsLeaf: true,
			Spec: spec.Spec{
				Title:            "Child B",
				Status:           spec.StatusValidated,
				DependsOn:        []string{"specs/x/parent/childA.md"},
				DispatchedTaskID: new(t1.String()),
			},
		},
	}
	tasks := []store.Task{
		{ID: t1, Title: "Task 1", Status: store.TaskStatusInProgress, SpecSourcePath: "specs/x/parent/childB.md"},
		{ID: t2, Title: "Task 2", Status: store.TaskStatusBacklog, DependsOn: []string{t1.String()}},
		{ID: t3, Title: "Task 3", Status: store.TaskStatusBacklog},
	}
	return specs, tasks
}

func edgeSet(g Graph) map[Edge]bool {
	m := make(map[Edge]bool, len(g.Edges))
	for _, e := range g.Edges {
		m[e] = true
	}
	return m
}

func nodeByID(g Graph, id string) (Node, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

func TestBuild_NodesAndEdges(t *testing.T) {
	specs, tasks := fixture()
	g := Build(specs, tasks, false)

	if len(g.Nodes) != 6 {
		t.Fatalf("want 6 nodes, got %d", len(g.Nodes))
	}
	es := edgeSet(g)
	want := []Edge{
		{From: SpecID("specs/x/parent.md"), To: SpecID("specs/x/parent/childA.md"), Kind: EdgeContainment},
		{From: SpecID("specs/x/parent.md"), To: SpecID("specs/x/parent/childB.md"), Kind: EdgeContainment},
		{From: SpecID("specs/x/parent/childA.md"), To: SpecID("specs/x/parent/childB.md"), Kind: EdgeSpecDep},
		{From: SpecID("specs/x/parent/childB.md"), To: TaskID(t1.String()), Kind: EdgeDispatch},
		{From: TaskID(t1.String()), To: TaskID(t2.String()), Kind: EdgeTaskDep},
	}
	for _, e := range want {
		if !es[e] {
			t.Errorf("missing edge %+v", e)
		}
	}
	if len(g.Edges) != len(want) {
		t.Errorf("want %d edges, got %d: %+v", len(want), len(g.Edges), g.Edges)
	}
}

func TestBuild_Blocked(t *testing.T) {
	specs, tasks := fixture()
	g := Build(specs, tasks, false)
	if !reflect.DeepEqual(g.Blocked, []string{TaskID(t2.String())}) {
		t.Errorf("blocked = %v, want [%s]", g.Blocked, TaskID(t2.String()))
	}

	// When the prerequisite is done, t2 is no longer blocked.
	tasks[0].Status = store.TaskStatusDone
	g = Build(specs, tasks, false)
	if len(g.Blocked) != 0 {
		t.Errorf("blocked = %v, want empty after prereq done", g.Blocked)
	}

	// It goes on with more, and what it had done stays on the branch.
	tasks[0].Status, tasks[0].Merges = store.TaskStatusInProgress, make([]store.Merge, 1)
	if g := Build(nil, tasks, false); len(g.Blocked) != 0 {
		t.Errorf("blocked = %v, want empty when prereq goes on", g.Blocked)
	}
}

func TestBuild_ArchivedDonePrereqDoesNotBlock(t *testing.T) {
	// A backlog task whose only prerequisite is done-and-archived must read as
	// ready in the default (archived-hidden) view: readiness is computed over
	// the full task set, not the displayed subset.
	tasks := []store.Task{
		{ID: t1, Status: store.TaskStatusDone, Archived: true},
		{ID: t2, Status: store.TaskStatusBacklog, DependsOn: []string{t1.String()}},
	}
	g := Build(nil, tasks, false)

	if _, shown := nodeByID(g, TaskID(t1.String())); shown {
		t.Error("archived prerequisite should be hidden in default view")
	}
	if len(g.Blocked) != 0 {
		t.Errorf("blocked = %v, want empty (prereq is done, just archived)", g.Blocked)
	}
}

func TestBuild_ArchivedExcludedByDefault(t *testing.T) {
	specs, tasks := fixture()
	specs = append(specs, spec.NodeResponse{
		Path:   "specs/x/old.md",
		IsLeaf: true,
		Spec:   spec.Spec{Title: "Old", Status: spec.StatusArchived},
	})
	tasks = append(tasks, store.Task{ID: t4, Title: "Archived task", Status: store.TaskStatusDone, Archived: true})

	g := Build(specs, tasks, false)
	if _, ok := nodeByID(g, SpecID("specs/x/old.md")); ok {
		t.Error("archived spec should be excluded by default")
	}
	if _, ok := nodeByID(g, TaskID(t4.String())); ok {
		t.Error("archived task should be excluded by default")
	}

	g = Build(specs, tasks, true)
	for _, id := range []string{SpecID("specs/x/old.md"), TaskID(t4.String())} {
		if n, ok := nodeByID(g, id); !ok || !n.Archived {
			t.Errorf("%s should appear when includeArchived, marked as archived: %+v", id, n)
		}
	}
	for _, n := range g.Nodes {
		if n.Archived && n.Ref != "specs/x/old.md" && n.Ref != t4.String() {
			t.Errorf("%s is marked as archived and is not", n.ID)
		}
	}
}

func TestBuild_SkipsDocNodes(t *testing.T) {
	specs := []spec.NodeResponse{
		{Path: "specs/readme.md", IsLeaf: true, Spec: spec.Spec{Doc: true}},
	}
	g := Build(specs, nil, false)
	if len(g.Nodes) != 0 {
		t.Errorf("doc node should be skipped, got %d nodes", len(g.Nodes))
	}
}

func TestBuild_DanglingEdgesDropped(t *testing.T) {
	// A spec depends_on a spec that isn't in the set; a task depends_on an
	// absent task; a dispatch points at an absent task. None should produce an
	// edge.
	specs := []spec.NodeResponse{
		{Path: "specs/a.md", IsLeaf: true, Spec: spec.Spec{
			Status:           spec.StatusValidated,
			DependsOn:        []string{"specs/missing.md"},
			DispatchedTaskID: new(t4.String()),
		}},
	}
	tasks := []store.Task{
		{ID: t2, Status: store.TaskStatusBacklog, DependsOn: []string{t4.String()}},
	}
	g := Build(specs, tasks, false)
	if len(g.Edges) != 0 {
		t.Errorf("dangling edges should be dropped, got %+v", g.Edges)
	}
}

// Two folders of a workspace can have a spec at the same path. Each is a node of
// its own, and what it depends on is the one in its own folder.
func TestBuild_SamePathInTwoFolders(t *testing.T) {
	at := func(folder, path string, s spec.Spec) spec.NodeResponse {
		s.Status = spec.StatusValidated
		return spec.NodeResponse{Path: path, Workspace: folder, IsLeaf: true, Spec: s}
	}
	after := spec.Spec{DependsOn: []string{"specs/a.md"}}
	g := Build([]spec.NodeResponse{
		at("/api", "specs/a.md", spec.Spec{}),
		at("/api", "specs/b.md", after),
		at("/web", "specs/a.md", spec.Spec{DispatchedTaskID: new(t1.String())}),
		at("/web", "specs/c.md", after),
		at("/docs", "specs/d.md", after),
	}, []store.Task{{ID: t1, Status: store.TaskStatusBacklog}}, false)

	var folders []string
	seen := map[string]bool{}
	for _, n := range g.Nodes {
		if seen[n.ID] {
			t.Errorf("two nodes have the ID %q", n.ID)
		}
		seen[n.ID] = true
		folders = append(folders, n.Workspace)
	}
	if want := []string{"/api", "/api", "/web", "/web", "/docs", ""}; !reflect.DeepEqual(folders, want) {
		t.Errorf("folders = %v, want %v", folders, want)
	}
	want := []Edge{
		{From: "spec:/api/specs/a.md", To: SpecID("specs/b.md"), Kind: EdgeSpecDep},
		{From: "spec:/web/specs/a.md", To: TaskID(t1.String()), Kind: EdgeDispatch},
		{From: "spec:/web/specs/a.md", To: SpecID("specs/c.md"), Kind: EdgeSpecDep},
		{From: "spec:/api/specs/a.md", To: SpecID("specs/d.md"), Kind: EdgeSpecDep},
	}
	if !reflect.DeepEqual(g.Edges, want) {
		t.Errorf("edges = %v, want %v", g.Edges, want)
	}
}
