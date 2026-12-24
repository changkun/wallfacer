// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"fmt"
	"net/http"
	"sync"

	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// flowRegistry returns the merged built-in + user-authored flow
// registry. Prefers the runner's registry when a runner is wired so
// the handler sees exactly the same catalog the dispatcher executes
// against. Tests without a runner fall back to a built-in-only
// singleton.
var (
	flowRegOnce sync.Once
	flowReg     *flow.Registry
)

func (h *Handler) flowsRegistry() *flow.Registry {
	if h.runner != nil {
		if reg := h.runner.FlowsRegistry(); reg != nil {
			return reg
		}
	}
	return flowRegistry()
}

func flowRegistry() *flow.Registry {
	flowRegOnce.Do(func() {
		flowReg = flow.NewBuiltinRegistry()
	})
	return flowReg
}

// StepResponse is the wire shape for a single step in a Flow. Fields
// match flow.Step with the addition of AgentName, which the handler
// resolves from the agents registry so the UI doesn't need a second
// round-trip per step.
type StepResponse struct {
	AgentSlug         string   `json:"agent_slug"`
	AgentName         string   `json:"agent_name,omitempty"`
	Optional          bool     `json:"optional,omitzero"`
	InputFrom         string   `json:"input_from,omitempty"`
	RunInParallelWith []string `json:"run_in_parallel_with,omitempty"`
}

// FlowResponse is the wire shape for a Flow surfaced on the agent-graph surface.
type FlowResponse struct {
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Builtin     bool           `json:"builtin"`
	Steps       []StepResponse `json:"steps"`
	// Agentic execution fields (run the flow through the topos runtime). Omitted
	// for ordinary flows so their responses are byte-identical.
	Agentic         bool   `json:"agentic,omitzero"`
	Dynamic         bool   `json:"dynamic,omitzero"`
	Topology        string `json:"topology,omitempty"`
	MaxHandoffDepth int    `json:"max_handoff_depth,omitzero"`
}

// describeFlow is the answer for f. known is where the names of the steps'
// agents come from; an agent it does not have gets no name.
func describeFlow(f flow.Flow, known *agents.Registry) FlowResponse {
	steps := make([]StepResponse, 0, len(f.Steps))
	for _, s := range f.Steps {
		agent, _ := known.Get(s.AgentSlug)
		steps = append(steps, StepResponse{
			AgentSlug:         s.AgentSlug,
			AgentName:         agent.Title,
			Optional:          s.Optional,
			InputFrom:         s.InputFrom,
			RunInParallelWith: s.RunInParallelWith,
		})
	}
	return FlowResponse{
		Slug:            f.Slug,
		Name:            f.Name,
		Description:     f.Description,
		Builtin:         f.Builtin,
		Steps:           steps,
		Agentic:         f.Agentic,
		Dynamic:         f.Dynamic,
		Topology:        string(f.Topology),
		MaxHandoffDepth: f.MaxHandoffDepth,
	}
}

// ListFlows returns the merged flow catalog in registration order.
func (h *Handler) ListFlows(w http.ResponseWriter, _ *http.Request) {
	flows := h.flowsRegistry().List()
	known := h.agentsRegistry()
	out := make([]FlowResponse, 0, len(flows))
	for _, f := range flows {
		out = append(out, describeFlow(f, known))
	}
	httpjson.Write(w, http.StatusOK, out)
}

// GetFlow returns one flow by slug. 404 when the slug is unknown.
func (h *Handler) GetFlow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	f, ok := h.flowsRegistry().Get(slug)
	if !ok {
		http.Error(w, "unknown flow: "+slug, http.StatusNotFound)
		return
	}
	httpjson.Write(w, http.StatusOK, describeFlow(f, h.agentsRegistry()))
}

// flowWriteRequest is the body shape for POST/PUT /api/flows. Uses
// the same field names as FlowResponse so UI forms can round-trip
// without renaming.
type flowWriteRequest struct {
	Slug        string               `json:"slug"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Steps       []flowStepWriteInput `json:"steps"`
	// Agentic execution fields (mirror FlowResponse). They round-trip the
	// topos runtime knobs through the flow editor; omitting them keeps a
	// flow on the legacy engine, byte-identical to before.
	Agentic         bool   `json:"agentic"`
	Dynamic         bool   `json:"dynamic"`
	Topology        string `json:"topology"`
	MaxHandoffDepth int    `json:"max_handoff_depth"`
}

type flowStepWriteInput struct {
	AgentSlug         string   `json:"agent_slug"`
	Optional          bool     `json:"optional"`
	InputFrom         string   `json:"input_from"`
	RunInParallelWith []string `json:"run_in_parallel_with"`
}

func (req flowWriteRequest) toFlow() flow.Flow {
	steps := make([]flow.Step, len(req.Steps))
	for i, s := range req.Steps {
		steps[i] = flow.Step{
			AgentSlug:         s.AgentSlug,
			Optional:          s.Optional,
			InputFrom:         s.InputFrom,
			RunInParallelWith: s.RunInParallelWith,
		}
	}
	return flow.Flow{
		Slug:            req.Slug,
		Name:            req.Name,
		Description:     req.Description,
		Steps:           steps,
		Agentic:         req.Agentic,
		Dynamic:         req.Dynamic,
		Topology:        flow.Topology(req.Topology),
		MaxHandoffDepth: req.MaxHandoffDepth,
	}
}

func (h *Handler) validateFlowWrite(req flowWriteRequest) error {
	if !sanitize.IsSlug(req.Slug) {
		return fmt.Errorf("slug %q is not kebab-case (2-40 chars, lowercase, digits, hyphens)", req.Slug)
	}
	if req.Name == "" {
		return errors.New("name is required")
	}
	if len(req.Steps) == 0 {
		return errors.New("flow must have at least one step")
	}
	aReg := h.agentsRegistry()
	seen := make(map[string]int, len(req.Steps))
	for i, s := range req.Steps {
		if s.AgentSlug == "" {
			return fmt.Errorf("step %d: agent_slug is required", i)
		}
		if _, ok := aReg.Get(s.AgentSlug); !ok {
			return fmt.Errorf("step %d: agent %q is not registered", i, s.AgentSlug)
		}
		// Reject before the seen[] overwrite below: AgentSlug is the unique key
		// for result wiring and parallel grouping, so two steps on the same
		// agent would silently corrupt the flow.
		if _, dup := seen[s.AgentSlug]; dup {
			return fmt.Errorf("step %d: duplicate agent_slug %q (each step must use a distinct agent)", i, s.AgentSlug)
		}
		seen[s.AgentSlug] = i
	}
	// Parallel-sibling references must resolve to a sibling in the
	// same flow, and a step must not list itself.
	for i, s := range req.Steps {
		for _, peer := range s.RunInParallelWith {
			if peer == s.AgentSlug {
				return fmt.Errorf("step %d: run_in_parallel_with cannot reference itself (%q)", i, peer)
			}
			if _, ok := seen[peer]; !ok {
				return fmt.Errorf("step %d: run_in_parallel_with %q is not a sibling step", i, peer)
			}
		}
	}
	// Agentic knobs. Topology is a closed enum; an empty value maps to the
	// orchestrator-worker default. A negative depth is meaningless. The
	// runtime ignores these on a non-agentic flow, so they are validated for
	// shape regardless of the flag rather than rejected when unused.
	switch flow.Topology(req.Topology) {
	case "", flow.TopologyOrchestratorWorker, flow.TopologyMesh:
	default:
		return fmt.Errorf("topology %q is not one of %q or %q", req.Topology, flow.TopologyOrchestratorWorker, flow.TopologyMesh)
	}
	if req.MaxHandoffDepth < 0 {
		return fmt.Errorf("max_handoff_depth must be >= 0, got %d", req.MaxHandoffDepth)
	}
	return nil
}

var failFlowFileTaken = newFailure(http.StatusConflict, "flow_file_taken",
	"There is already a file for this fleet, and it cannot be read. Repair or delete the file, or use another name.")

// CreateFlow handles POST /api/flows.
func (h *Handler) CreateFlow(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[flowWriteRequest](w, r)
	if !ok {
		return
	}
	if err := h.validateFlowWrite(*req); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if flow.IsBuiltin(req.Slug) {
		http.Error(w, fmt.Sprintf("slug %q is a built-in; pick a different slug", req.Slug), http.StatusConflict)
		return
	}
	if _, dup := h.flowsRegistry().Get(req.Slug); dup {
		http.Error(w, fmt.Sprintf("slug %q already exists", req.Slug), http.StatusConflict)
		return
	}
	dir := h.runner.FlowsDir()
	if dir == "" {
		http.Error(w, "flows directory not configured", http.StatusServiceUnavailable)
		return
	}
	f := req.toFlow()
	if err := flow.WriteUserFlow(dir, f); errors.Is(err, yamldir.ErrFileTaken) {
		fail(w, r, failFlowFileTaken, err)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.runner.ReloadFlows(); err != nil {
		http.Error(w, "wrote flow but reload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	httpjson.Write(w, http.StatusCreated, describeFlow(f, h.agentsRegistry()))
}

// UpdateFlow handles PUT /api/flows/{slug}. Built-in flows are
// read-only.
func (h *Handler) UpdateFlow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if flow.IsBuiltin(slug) {
		http.Error(w, fmt.Sprintf("flow %q is built-in and read-only; clone it first", slug), http.StatusConflict)
		return
	}
	if _, exists := h.flowsRegistry().Get(slug); !exists {
		http.Error(w, "unknown flow: "+slug, http.StatusNotFound)
		return
	}
	req, ok := httpjson.DecodeBody[flowWriteRequest](w, r)
	if !ok {
		return
	}
	req.Slug = slug
	if err := h.validateFlowWrite(*req); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	dir := h.runner.FlowsDir()
	if dir == "" {
		http.Error(w, "flows directory not configured", http.StatusServiceUnavailable)
		return
	}
	f := req.toFlow()
	if err := flow.WriteUserFlow(dir, f); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.runner.ReloadFlows(); err != nil {
		http.Error(w, "wrote flow but reload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	httpjson.Write(w, http.StatusOK, describeFlow(f, h.agentsRegistry()))
}

// DeleteFlow handles DELETE /api/flows/{slug}.
func (h *Handler) DeleteFlow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if flow.IsBuiltin(slug) {
		http.Error(w, fmt.Sprintf("flow %q is built-in and cannot be deleted", slug), http.StatusConflict)
		return
	}
	dir := h.runner.FlowsDir()
	if dir == "" {
		http.Error(w, "flows directory not configured", http.StatusServiceUnavailable)
		return
	}
	if err := flow.DeleteUserFlow(dir, slug); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.runner.ReloadFlows(); err != nil {
		http.Error(w, "deleted flow but reload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
