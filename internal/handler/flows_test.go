// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TestDescribeFlow_AgenticFields asserts describeFlow serializes the agentic
// execution fields (agentic/dynamic/topology/max_handoff_depth), and that an
// ordinary flow omits them so its response stays byte-identical.
func TestDescribeFlow_AgenticFields(t *testing.T) {
	t.Parallel()
	resp := describeFlow(flow.Flow{
		Slug: "mesh", Name: "Mesh", Agentic: true, Dynamic: true,
		Topology: flow.TopologyMesh, MaxHandoffDepth: 4,
		Steps: []flow.Step{{AgentSlug: "lead"}},
	}, agents.NewBuiltinRegistry())
	if !resp.Agentic || !resp.Dynamic || resp.Topology != "mesh" || resp.MaxHandoffDepth != 4 {
		t.Errorf("agentic fields not serialized: %+v", resp)
	}
	plain, _ := json.Marshal(describeFlow(flow.Flow{
		Slug: "impl", Name: "Implement", Steps: []flow.Step{{AgentSlug: "impl"}},
	}, agents.NewBuiltinRegistry()), jsonopt.Write)
	for _, k := range []string{"agentic", "dynamic", "topology", "max_handoff_depth"} {
		if strings.Contains(string(plain), k) {
			t.Errorf("ordinary flow leaked %q: %s", k, plain)
		}
	}
}

// TestFlowWrite_AgenticFieldsRoundTrip asserts the write request carries the
// agentic execution knobs onto the flow (so the editor can persist them), and
// that a topology has to exist and a depth cannot be negative.
func TestFlowWrite_AgenticFieldsRoundTrip(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)

	req := flowWriteRequest{
		Slug: "mesh-demo", Name: "Mesh Demo",
		Agentic: true, Dynamic: true, Topology: "mesh", MaxHandoffDepth: 4,
		Steps: []flowStepWriteInput{{AgentSlug: "impl"}, {AgentSlug: "test"}},
	}
	f := req.toFlow()
	if !f.Agentic || !f.Dynamic || f.Topology != flow.TopologyMesh || f.MaxHandoffDepth != 4 {
		t.Errorf("agentic fields not carried onto flow: %+v", f)
	}
	known := h.agentsRegistry()
	if refused := req.refusal(known); refused != nil {
		t.Errorf("a mesh was refused with %s", refused.failure.Code())
	}

	unknown, negative, standard := req, req, req
	unknown.Topology = "ring"
	negative.MaxHandoffDepth = -1
	standard.Topology = ""
	if refused := unknown.refusal(known); refused == nil || refused.failure != failFlowTopology {
		t.Errorf("an unknown topology: %+v", refused)
	}
	if refused := negative.refusal(known); refused == nil || refused.failure != failFlowHandoffDepth {
		t.Errorf("a negative depth: %+v", refused)
	}
	if refused := standard.refusal(known); refused != nil {
		t.Errorf("no topology was refused with %s", refused.failure.Code())
	}
}

// TestListFlows_ReturnsBuiltins asserts every built-in flow shows up
// with a non-empty slug/name, declares builtin=true, and that the
// "implement" flow includes the terminal parallel triple.
func TestListFlows_ReturnsBuiltins(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	req := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	w := httptest.NewRecorder()
	h.ListFlows(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var got []FlowResponse
	if err := json.UnmarshalRead(w.Body, &got, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	bySlug := map[string]FlowResponse{}
	for _, f := range got {
		if f.Slug == "" {
			t.Errorf("empty slug in response")
		}
		if f.Name == "" {
			t.Errorf("%s: empty name", f.Slug)
		}
		if !f.Builtin {
			t.Errorf("%s: expected builtin=true", f.Slug)
		}
		bySlug[f.Slug] = f
	}
	for _, slug := range []string{"implement"} {
		if _, ok := bySlug[slug]; !ok {
			t.Errorf("missing expected flow %q", slug)
		}
	}
	impl, ok := bySlug["implement"]
	if !ok {
		t.Fatal("implement flow missing")
	}
	// Confirm parallel triple surfaces in the step list.
	triple := map[string]bool{"commit-msg": false, "title": false, "oversight": false}
	for _, s := range impl.Steps {
		if _, ok := triple[s.AgentSlug]; ok {
			triple[s.AgentSlug] = len(s.RunInParallelWith) == 2
		}
	}
	for slug, ok := range triple {
		if !ok {
			t.Errorf("implement step %q missing expected run_in_parallel_with pair", slug)
		}
	}
}
