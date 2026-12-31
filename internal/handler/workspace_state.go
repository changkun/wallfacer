// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"reflect"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// GetWorkspace returns the workspace with its settings and the state of its
// automation.
func (b *Board) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.State(r.Context()))
}

// sendWorkspace sends the state of the workspace unless the client knows it.
func (s *boardStream) sendWorkspace(ctx context.Context) error {
	now := s.State(ctx)
	if s.shown != nil && reflect.DeepEqual(*s.shown, now) {
		return nil
	}
	s.shown = &now
	return s.out.JSON("workspace", now)
}

// UpdateAutomation sets the switches of the workspace that the body has, and
// returns all of them.
func (b *Board) UpdateAutomation(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[core.AutomationChange](w, r)
	if !ok {
		return
	}
	if refused := b.SetAutomation(r.Context(), req); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, b.AutomationSwitches())
}
