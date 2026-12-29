// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package graph builds the graph of specs and tasks that the map of the plan shows. It holds pure functions of a spec tree and the list of tasks, and
// neither reads nor changes the store.
package graph

import (
	"path/filepath"
	"slices"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// NodeKind distinguishes spec nodes from task nodes.
//
//ts:export GraphNodeKind
type NodeKind string

// Node kinds.
const (
	NodeSpec NodeKind = "spec"
	NodeTask NodeKind = "task"
)

// EdgeKind enumerates the four relationship types the graph draws.
//
//ts:export GraphEdgeKind
type EdgeKind string

// Edge kinds.
const (
	// EdgeContainment is a parent spec → child spec tree edge.
	EdgeContainment EdgeKind = "containment"
	// EdgeDispatch is a leaf spec → the task it materialized.
	EdgeDispatch EdgeKind = "dispatch"
	// EdgeSpecDep is a prerequisite spec → a spec that depends_on it.
	EdgeSpecDep EdgeKind = "spec_dep"
	// EdgeTaskDep is a prerequisite task → a task that depends_on it.
	EdgeTaskDep EdgeKind = "task_dep"
)

// Node is one vertex of the unified graph.
//
//ts:export GraphNode
type Node struct {
	ID        string   `json:"id"`                  // "spec:<path>" or "task:<uuid>"; see SpecID
	Kind      NodeKind `json:"kind"`                // spec | task
	Label     string   `json:"label"`               // display label
	Status    string   `json:"status"`              // spec lifecycle or task status
	Ref       string   `json:"ref"`                 // spec path or task id, which its page is opened with
	Workspace string   `json:"workspace,omitempty"` // the folder that the path of a spec is relative to
	Archived  bool     `json:"archived,omitzero"`   // in the graph only because the archive was asked for
}

// Edge is one directed relationship, from what comes first to what depends on it.
//
//ts:export GraphEdge
type Edge struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Kind EdgeKind `json:"kind"`
}

// Graph is the full serialized response for GET …/graph.
//
//ts:export
type Graph struct {
	Nodes   []Node   `json:"nodes"`
	Edges   []Edge   `json:"edges"`
	Blocked []string `json:"blocked"` // node IDs whose prerequisites are unmet
}

// SpecID returns the node ID of the spec at path. Where several folders have a
// spec at the same path, the ID has the path with the folder in front.
func SpecID(path string) string { return "spec:" + path }

// TaskID returns the node ID for a task UUID string.
func TaskID(id string) string { return "task:" + id }

// Build assembles the unified graph from a spec tree (as returned by
// spec.SerializeTree / Handler.specTree) and the task list. When
// includeArchived is false, archived specs and archived tasks are excluded
// (matching the Map's "Show archived" toggle). Free-form doc nodes (no
// lifecycle, no edges) are always excluded from the graph.
func Build(specs []spec.NodeResponse, tasks []store.Task, includeArchived bool) Graph {
	g := Graph{Nodes: []Node{}, Edges: []Edge{}, Blocked: []string{}}

	// Readiness is computed over the FULL task set, independent of which nodes
	// are displayed: a prerequisite that is done-and-archived must still count
	// as satisfied even when archived nodes are hidden, or a ready backlog task
	// would wrongly read as blocked in the default view.
	taskDone := func(id string) bool {
		for _, t := range tasks {
			if t.ID.String() == id {
				return t.HasLanded()
			}
		}
		return false // unknown / absent prerequisite is unmet
	}

	// Display set: which tasks render (and therefore which task-incident edges
	// are kept). Edges to a hidden task are dropped as dangling.
	shown := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		if t.Archived && !includeArchived {
			continue
		}
		shown[t.ID.String()] = true
	}

	// --- spec nodes + spec edges ---
	specs = slices.DeleteFunc(slices.Clone(specs), func(n spec.NodeResponse) bool {
		return n.Spec.Doc || (n.Spec.Status == spec.StatusArchived && !includeArchived)
	})
	foldersOf := make(map[string][]string, len(specs)) // path → the folders that have it
	for _, n := range specs {
		foldersOf[n.Path] = append(foldersOf[n.Path], n.Workspace)
	}
	specID := func(folder, path string) string {
		if len(foldersOf[path]) > 1 {
			return SpecID(filepath.ToSlash(folder) + "/" + path)
		}
		return SpecID(path)
	}

	for _, n := range specs {
		s := n.Spec
		id := specID(n.Workspace, n.Path)
		g.Nodes = append(g.Nodes, Node{
			ID:        id,
			Kind:      NodeSpec,
			Label:     specLabel(n),
			Status:    string(s.Status),
			Ref:       n.Path,
			Workspace: n.Workspace,
			Archived:  s.Status == spec.StatusArchived,
		})

		// containment: parent → each child spec present in the set.
		for _, child := range n.Children {
			if slices.Contains(foldersOf[child], n.Workspace) {
				g.Edges = append(g.Edges, Edge{From: id, To: specID(n.Workspace, child), Kind: EdgeContainment})
			}
		}
		// spec_dep: each prerequisite spec → this spec. The one in the same folder
		// is meant, and only without it one in another, as when a spec is dispatched.
		for _, dep := range s.DependsOn {
			in := foldersOf[dep]
			if len(in) == 0 {
				continue
			}
			folder := in[0]
			if slices.Contains(in, n.Workspace) {
				folder = n.Workspace
			}
			g.Edges = append(g.Edges, Edge{From: specID(folder, dep), To: id, Kind: EdgeSpecDep})
		}
		// dispatch: leaf spec → its materialized task, when displayed.
		if s.DispatchedTaskID != nil && shown[*s.DispatchedTaskID] {
			g.Edges = append(g.Edges, Edge{From: id, To: TaskID(*s.DispatchedTaskID), Kind: EdgeDispatch})
		}
	}

	// --- task nodes + task_dep edges + blocked set ---
	// Iterate the original slice (not the map) for deterministic ordering.
	for _, t := range tasks {
		if t.Archived && !includeArchived {
			continue
		}
		tid := t.ID.String()
		id := TaskID(tid)

		blocked := false
		for _, dep := range t.DependsOn {
			if !taskDone(dep) {
				blocked = true
			}
			if shown[dep] {
				g.Edges = append(g.Edges, Edge{From: TaskID(dep), To: id, Kind: EdgeTaskDep})
			}
		}

		g.Nodes = append(g.Nodes, Node{
			ID:       id,
			Kind:     NodeTask,
			Label:    t.Label(),
			Status:   string(t.Status),
			Ref:      tid,
			Archived: t.Archived,
		})
		if t.Status == store.TaskStatusBacklog && blocked {
			g.Blocked = append(g.Blocked, id)
		}
	}
	return g
}

// specLabel prefers the spec title, falling back to the path so a titleless
// spec still reads.
func specLabel(n spec.NodeResponse) string {
	if n.Spec.Title != "" {
		return n.Spec.Title
	}
	return n.Path
}
