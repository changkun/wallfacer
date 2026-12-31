// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func TestCreateFlow_Refusals(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	makeJudge(t, h) // so that nothing is wrong with a flow but what its name says
	for name, c := range map[string]struct {
		body   string
		status int
		code   string
	}{
		"the slug of a built-in flow": {`{"slug":"implement","name":"Shadow","steps":[{"agent_slug":"impl"}]}`, http.StatusConflict, "flow_exists"},
		"a step parallel to itself":   {`{"slug":"self-par","name":"Self","steps":[{"agent_slug":"impl","run_in_parallel_with":["impl"]}]}`, http.StatusUnprocessableEntity, "flow_parallel_invalid"},
		"one agent in two steps":      {`{"slug":"dup","name":"Dup","steps":[{"agent_slug":"impl"},{"agent_slug":"impl","input_from":"impl"}]}`, http.StatusUnprocessableEntity, "flow_agent_repeated"},
		"an agent of every task":      {`{"slug":"title-1","name":"T","steps":[{"agent_slug":"title"}]}`, http.StatusUnprocessableEntity, "flow_step_agent_unknown"},
		"back to a later step":        {`{"slug":"back","name":"B","steps":[{"agent_slug":"impl","back_to":"judge"},{"agent_slug":"judge"}]}`, http.StatusUnprocessableEntity, "flow_back_to_invalid"},
		"back too often":              {`{"slug":"often","name":"O","steps":[{"agent_slug":"impl"},{"agent_slug":"judge","back_to":"impl","at_most":11}]}`, http.StatusUnprocessableEntity, "flow_rounds_invalid"},
		"an unknown topology":         {`{"slug":"ring","name":"R","topology":"ring","steps":[{"agent_slug":"impl"}]}`, http.StatusUnprocessableEntity, "flow_topology_unknown"},
		"fewer than no handoffs":      {`{"slug":"less","name":"L","max_handoff_depth":-1,"steps":[{"agent_slug":"impl"}]}`, http.StatusUnprocessableEntity, "flow_handoff_depth_invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			wantResponse(t, callRoute(t, h.api.CreateFlow, http.MethodPost, "/api/flows", c.body), c.status, c.code)
		})
	}
}

func TestUpdateFlow_BuiltinReturns409(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	body, _ := json.Marshal(map[string]any{
		"name":  "Tamper",
		"steps": []map[string]any{{"agent_slug": "impl"}},
	}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPut, "/api/flows/implement", bytes.NewReader(body))
	req.SetPathValue("slug", "implement")
	rec := httptest.NewRecorder()
	h.api.UpdateFlow(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", rec.Code)
	}
}
