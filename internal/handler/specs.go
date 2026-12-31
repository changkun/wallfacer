// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
)

// GetSpecTree returns the spec tree both merged (flat Nodes/Progress/Index) and
// grouped per workspace folder (Groups), so the navigation can show specs from
// different folders separately.
func (b *Board) GetSpecTree(w http.ResponseWriter, _ *http.Request) {
	reply.JSON(w, http.StatusOK, b.SpecTree())
}

// SpecTreeStream sends SSE notifications when the spec tree changes.
// The server polls the spec directories every 3 seconds and sends the
// full tree data only when it differs from the previous snapshot.
// Changes to the roadmap (specs/README.md) also fire a snapshot via
// this path since the poller serializes the full TreeResponse and
// compares the JSON — any field-level change drives a new event.
func (b *Board) SpecTreeStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}

	send := func(tree core.SpecTree) ([]byte, bool) {
		data, err := json.Marshal(tree, jsonopt.Answer)
		if err != nil {
			return nil, false
		}
		if err := stream.Event("snapshot", data); err != nil {
			return nil, false
		}
		return data, true
	}

	curData, ok := send(b.SpecTree())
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
			nextData, err := json.Marshal(b.SpecTree(), jsonopt.Answer)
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
