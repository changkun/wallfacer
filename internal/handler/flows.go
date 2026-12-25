// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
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

// In the console a flow is called a fleet.
var (
	failFlowNotFound = newFailure(http.StatusNotFound, "flow_not_found",
		"This fleet does not exist or was deleted.")
	failFlowBuiltIn = newFailure(http.StatusConflict, "flow_built_in",
		"This fleet is built in and stays as it is. Make a copy and change the copy.")
	failFlowExists = newFailure(http.StatusConflict, "flow_exists",
		"There is already a fleet with this short name. Choose another one.")
	failFlowFileTaken = newFailure(http.StatusConflict, "flow_file_taken",
		"There is already a file for this fleet, and it cannot be read. Repair or delete the file, or use another name.")
	failFlowSlug = newFailure(http.StatusUnprocessableEntity, "flow_slug_invalid",
		"The short name of a fleet has 2 to 40 lower-case letters, digits and hyphens, like build-and-test.")
	failFlowNameMissing = newFailure(http.StatusUnprocessableEntity, "flow_name_missing",
		"The fleet has no name. Write one and save again.")
	failFlowStepsMissing = newFailure(http.StatusUnprocessableEntity, "flow_steps_missing",
		"The fleet has no steps. Add at least one agent.")
	failFlowStepAgent = newFailure(http.StatusUnprocessableEntity, "flow_step_agent_unknown",
		"A step of the fleet has no agent, or one that does not exist. Choose an agent for it.")
	failFlowAgentTwice = newFailure(http.StatusUnprocessableEntity, "flow_agent_repeated",
		"The same agent has two steps. Every step needs an agent of its own; make a copy of the agent for the second one.")
	failFlowParallel = newFailure(http.StatusUnprocessableEntity, "flow_parallel_invalid",
		"A step runs next to a step that is not in the fleet, or next to itself. Choose another step of the fleet.")
	failFlowTopology = newFailure(http.StatusUnprocessableEntity, "flow_topology_unknown",
		"The fleet names a way of working together that does not exist. Choose one of those listed.")
	failFlowHandoffDepth = newFailure(http.StatusUnprocessableEntity, "flow_handoff_depth_invalid",
		"The number of handoffs cannot be negative. Enter 0 or more.")
	failFlowNotSaved = newFailure(http.StatusInternalServerError, "flow_not_saved",
		"The change to the fleet could not be saved. Check its folder and the free space on the disk, then try again.")
	failFlowsNotReloaded = newFailure(http.StatusInternalServerError, "flows_not_reloaded",
		"The change is saved, but the fleets could not be read again. Restart Wallfacer to use it.")
)

// StepResponse is one step of a flow, with the title of its agent.
//
//ts:export FlowStep
type StepResponse struct {
	AgentSlug         string   `json:"agent_slug"`
	AgentName         string   `json:"agent_name,omitempty"`
	Optional          bool     `json:"optional,omitzero"`
	InputFrom         string   `json:"input_from,omitempty"`
	RunInParallelWith []string `json:"run_in_parallel_with,omitempty"`
}

// FlowResponse is a flow as the console shows it.
//
//ts:export FlowDefinition
type FlowResponse struct {
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Builtin     bool           `json:"builtin"`
	Steps       []StepResponse `json:"steps"`
	// Agentic runs the flow in the topos runtime, which the fields after it set.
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

// GetFlow returns one flow.
func (h *Handler) GetFlow(w http.ResponseWriter, r *http.Request) {
	f, ok := h.flowsRegistry().Get(r.PathValue("slug"))
	if !ok {
		fail(w, r, failFlowNotFound, nil)
		return
	}
	httpjson.Write(w, http.StatusOK, describeFlow(f, h.agentsRegistry()))
}

// flowWriteRequest is the body shape for POST/PUT /api/flows. Uses
// the same field names as FlowResponse so UI forms can round-trip
// without renaming.
type flowWriteRequest struct {
	Slug            string               `json:"slug"`
	Name            string               `json:"name"`
	Description     string               `json:"description"`
	Steps           []flowStepWriteInput `json:"steps"`
	Agentic         bool                 `json:"agentic"`
	Dynamic         bool                 `json:"dynamic"`
	Topology        string               `json:"topology"`
	MaxHandoffDepth int                  `json:"max_handoff_depth"`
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

// refusal returns why the flow cannot be stored as it is, or nil. A refusal about
// a step has its number, counted from 1, in details.step.
func (req flowWriteRequest) refusal(known *agents.Registry) *refusal {
	switch {
	case !sanitize.IsSlug(req.Slug):
		return &refusal{failure: failFlowSlug}
	case req.Name == "":
		return &refusal{failure: failFlowNameMissing}
	case len(req.Steps) == 0:
		return &refusal{failure: failFlowStepsMissing}
	}
	// The result of a step is found by its agent, so an agent has one step.
	hasStep := make(map[string]bool, len(req.Steps))
	for i, s := range req.Steps {
		details := map[string]any{"step": i + 1, "agent": s.AgentSlug}
		if _, ok := known.Get(s.AgentSlug); !ok {
			return &refusal{failure: failFlowStepAgent, details: details}
		}
		if hasStep[s.AgentSlug] {
			return &refusal{failure: failFlowAgentTwice, details: details}
		}
		hasStep[s.AgentSlug] = true
	}
	for i, s := range req.Steps {
		for _, peer := range s.RunInParallelWith {
			if peer == s.AgentSlug || !hasStep[peer] {
				return &refusal{failure: failFlowParallel, details: map[string]any{"step": i + 1, "agent": peer}}
			}
		}
	}
	switch flow.Topology(req.Topology) {
	case "", flow.TopologyOrchestratorWorker, flow.TopologyMesh:
	default:
		return &refusal{failure: failFlowTopology, details: map[string]any{"topology": req.Topology}}
	}
	if req.MaxHandoffDepth < 0 {
		return &refusal{failure: failFlowHandoffDepth}
	}
	return nil
}

// CreateFlow stores a new flow of the user.
func (h *Handler) CreateFlow(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[flowWriteRequest](w, r)
	if !ok {
		return
	}
	if _, taken := h.flowsRegistry().Get(req.Slug); taken {
		fail(w, r, failFlowExists, nil)
		return
	}
	h.saveFlow(w, r, *req, http.StatusCreated)
}

// UpdateFlow replaces a flow of the user. The slug in the address counts, so a
// flow cannot be renamed.
func (h *Handler) UpdateFlow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if flow.IsBuiltin(slug) {
		fail(w, r, failFlowBuiltIn, nil)
		return
	}
	if _, exists := h.flowsRegistry().Get(slug); !exists {
		fail(w, r, failFlowNotFound, nil)
		return
	}
	req, ok := decodeBody[flowWriteRequest](w, r)
	if !ok {
		return
	}
	req.Slug = slug
	h.saveFlow(w, r, *req, http.StatusOK)
}

// saveFlow stores the flow and answers with it and the given status.
func (h *Handler) saveFlow(w http.ResponseWriter, r *http.Request, req flowWriteRequest, status int) {
	known := h.agentsRegistry()
	if refused := req.refusal(known); refused != nil {
		refused.answer(w, r)
		return
	}
	f := req.toFlow()
	if err := flow.WriteUserFlow(h.runner.FlowsDir(), f); errors.Is(err, yamldir.ErrFileTaken) {
		fail(w, r, failFlowFileTaken, err)
		return
	} else if err != nil {
		fail(w, r, failFlowNotSaved, err)
		return
	}
	if err := h.runner.ReloadFlows(); err != nil {
		fail(w, r, failFlowsNotReloaded, err)
		return
	}
	httpjson.Write(w, status, describeFlow(f, known))
}

// DeleteFlow deletes a flow of the user, or its broken file. It is no error when
// there is none.
func (h *Handler) DeleteFlow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if flow.IsBuiltin(slug) {
		fail(w, r, failFlowBuiltIn, nil)
		return
	}
	if err := flow.DeleteUserFlow(h.runner.FlowsDir(), slug); err != nil {
		fail(w, r, failFlowNotSaved, err)
		return
	}
	if err := h.runner.ReloadFlows(); err != nil {
		fail(w, r, failFlowsNotReloaded, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
