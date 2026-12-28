// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"
	"latere.ai/x/wallfacer/internal/reply"
)

// DefinitionProblem is a file of the user's that defines no agent or flow until
// it is repaired. The others are not affected.
//
//ts:export
type DefinitionProblem struct {
	Kind   string `json:"kind"`   // "agent" or "flow"
	File   string `json:"file"`   // name of the file in the directory of its kind
	Reason string `json:"reason"` // what the file has wrong, for the person who edits it
}

// ListDefinitionProblems returns the agent and flow files that were left out.
func (h *Handler) ListDefinitionProblems(w http.ResponseWriter, _ *http.Request) {
	out := []DefinitionProblem{}
	add := func(kind string, problems []yamldir.Problem) {
		for _, p := range problems {
			out = append(out, DefinitionProblem{Kind: kind, File: filepath.Base(p.Path), Reason: p.Err.Error()})
		}
	}
	add("agent", h.agentsRegistry().Problems())
	add("flow", h.flowsRegistry().Problems())
	reply.JSON(w, http.StatusOK, out)
}
