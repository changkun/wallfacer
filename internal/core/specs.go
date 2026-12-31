// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"log/slog"
	"maps"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/spec"
)

// SpecGroup is one workspace folder's spec tree, self-contained so a folder's
// Nodes / Progress / Index can never collide with another folder's (two folders
// may both have a `local/` track or a `README.md` root). The frontend renders
// each group separately, keyed by Workspace.
//
//ts:export SpecGroup
type SpecGroup struct {
	Workspace string                   `json:"workspace"` // the folder's absolute path
	Label     string                   `json:"label"`     // the folder's name
	Nodes     []spec.NodeResponse      `json:"nodes"`
	Progress  map[string]spec.Progress `json:"progress"`
	Index     *spec.Index              `json:"index,omitzero"`
}

// SpecTree carries the specs of every folder merged, and apart in
// Groups. Each node of either names its folder.
//
//ts:export SpecTree
type SpecTree struct {
	spec.TreeResponse
	Groups []SpecGroup `json:"groups"`
}

// SpecTree reads the spec trees of the workspace. A folder is left out
// when it has neither specs nor a roadmap (specs/README.md).
func (b *Board) SpecTree() SpecTree {
	out := SpecTree{
		Progress: map[string]spec.Progress{},
		Groups:   []SpecGroup{},
	}
	projects, err := b.Store.Projects().List()
	if err != nil {
		slog.Warn("the specs are listed without their projects", "workspace", b.id, "err", err)
	}
	for _, place := range b.SpecPlaces() {
		ws := place.Folder
		tree, err := place.Tree()
		if err != nil {
			continue // the folder has no specs
		}
		index, err := spec.ResolveIndex([]spec.Place{place})
		if err != nil {
			slog.Warn("resolve roadmap index failed", "workspace", ws, "err", err)
		}
		resp := spec.SerializeTree(tree)
		if len(resp.Nodes) == 0 && index == nil {
			continue
		}
		for i := range resp.Nodes {
			resp.Nodes[i].Workspace = ws
			resp.Nodes[i].Project, _ = project.OfSpec(projects, project.Spec{Folder: ws, Path: resp.Nodes[i].Path})
		}
		out.Groups = append(out.Groups, SpecGroup{
			Workspace: ws, Label: filepath.Base(ws), Nodes: resp.Nodes, Progress: resp.Progress, Index: index,
		})
		out.Nodes = append(out.Nodes, resp.Nodes...)
		maps.Copy(out.Progress, resp.Progress)
		if out.Index == nil {
			out.Index = index
		}
	}
	return out
}
