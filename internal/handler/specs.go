// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// specGroup is one workspace folder's spec tree, self-contained so a folder's
// Nodes / Progress / Index can never collide with another folder's (two folders
// may both have a `local/` track or a `README.md` root). The frontend renders
// each group separately, keyed by Workspace.
//
//ts:export SpecGroup
type specGroup struct {
	Workspace string                   `json:"workspace"` // the folder's absolute path
	Label     string                   `json:"label"`     // the folder's name
	Nodes     []spec.NodeResponse      `json:"nodes"`
	Progress  map[string]spec.Progress `json:"progress"`
	Index     *spec.Index              `json:"index,omitzero"`
}

// specTreeResponse carries the specs of every folder merged, and apart in
// Groups. Each node of either names its folder.
//
//ts:export SpecTree
type specTreeResponse struct {
	spec.TreeResponse
	Groups []specGroup `json:"groups"`
}

// specTree reads the spec trees of the visible workspace. A folder is left out
// when it has neither specs nor a roadmap (specs/README.md).
func (h *Handler) specTree(ctx context.Context) specTreeResponse {
	out := specTreeResponse{
		TreeResponse: spec.TreeResponse{Progress: map[string]spec.Progress{}},
		Groups:       []specGroup{},
	}
	for _, ws := range h.visibleWorkspaces(ctx) {
		tree, err := spec.BuildTree(filepath.Join(ws, "specs"))
		if err != nil {
			continue // the folder has no specs
		}
		index, err := spec.ResolveIndex([]string{ws})
		if err != nil {
			slog.Warn("resolve roadmap index failed", "workspace", ws, "err", err)
		}
		resp := spec.SerializeTree(tree)
		if len(resp.Nodes) == 0 && index == nil {
			continue
		}
		for i := range resp.Nodes {
			resp.Nodes[i].Workspace = ws
		}
		out.Groups = append(out.Groups, specGroup{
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

// GetSpecTree returns the spec tree both merged (flat Nodes/Progress/Index) and
// grouped per workspace folder (Groups), so the navigation can show specs from
// different folders separately while older consumers keep working.
func (h *Handler) GetSpecTree(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, h.specTree(r.Context()))
}

// SpecTreeStream sends SSE notifications when the spec tree changes.
// The server polls the spec directories every 3 seconds and sends the
// full tree data only when it differs from the previous snapshot.
// Changes to the roadmap (specs/README.md) also fire a snapshot via
// this path since the poller serializes the full TreeResponse and
// compares the JSON — any field-level change drives a new event.
func (h *Handler) SpecTreeStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}

	send := func(tree specTreeResponse) ([]byte, bool) {
		data, err := json.Marshal(tree, jsonopt.Write)
		if err != nil {
			return nil, false
		}
		if err := stream.Event("snapshot", data); err != nil {
			return nil, false
		}
		return data, true
	}

	curData, ok := send(h.specTree(r.Context()))
	if !ok {
		return
	}

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if err := stream.Heartbeat(); err != nil {
				return
			}
		case <-ticker.C:
			nextData, err := json.Marshal(h.specTree(r.Context()), jsonopt.Write)
			if err != nil {
				continue
			}
			if string(nextData) != string(curData) {
				if err := stream.Event("snapshot", nextData); err != nil {
					return
				}
				curData = nextData
			}
		}
	}
}
