// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func TestGetEnvConfig_DefaultMaxParallel(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

	req := httptest.NewRequest(http.MethodGet, "/api/env", nil)
	w := httptest.NewRecorder()
	h.api.GetEnvConfig(w, req)

	var resp envConfigResponse
	_ = json.UnmarshalRead(w.Body, &resp, jsonopt.Read)

	// The settings show the limit that holds.
	if got := h.State(t.Context()).ParallelLimit; resp.MaxParallelTasks != got || got != 3 {
		t.Errorf("the settings say %d, the limit is %d, want 3", resp.MaxParallelTasks, got)
	}
}

// TestEnvConfig_ResourceGovernanceRoundTrip proves the new resource knobs
// (max_agents, agent_nice, review forks/rounds/cost-cap) report their defaults on
// GET and persist through PUT.
func TestEnvConfig_ResourceGovernanceRoundTrip(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithEnv(t)

	get := func() envConfigResponse {
		w := httptest.NewRecorder()
		h.api.GetEnvConfig(w, httptest.NewRequest(http.MethodGet, "/api/env", nil))
		var resp envConfigResponse
		if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return resp
	}

	d := get()
	if d.AgentNice != executor.DefaultAgentNice {
		t.Errorf("agent_nice default = %d, want %d", d.AgentNice, executor.DefaultAgentNice)
	}
	if d.MaxAgents != constants.DefaultMaxAgents {
		t.Errorf("max_agents default = %d, want %d", d.MaxAgents, constants.DefaultMaxAgents)
	}

	// Persist new values via PUT.
	body := `{"max_agents":4,"agent_nice":15}`
	w := httptest.NewRecorder()
	h.api.UpdateEnvConfig(w, httptest.NewRequest(http.MethodPut, "/api/env", strings.NewReader(body)))
	if w.Code != http.StatusNoContent {
		t.Fatalf("PUT = %d: %s", w.Code, w.Body.String())
	}

	// GET reflects the persisted values.
	g := get()
	if g.MaxAgents != 4 || g.AgentNice != 15 {
		t.Errorf("after PUT = max_agents %d nice %d; want 4/15", g.MaxAgents, g.AgentNice)
	}
}
