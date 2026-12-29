// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/yamldir"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failAgentNotFound = newFailure(http.StatusNotFound, "agent_not_found",
		"This agent does not exist or was deleted.")
	failAgentBuiltIn = newFailure(http.StatusConflict, "agent_built_in",
		"This agent is built in and stays as it is. Make a copy and change the copy.")
	failAgentExists = newFailure(http.StatusConflict, "agent_exists",
		"There is already an agent with this short name. Choose another one.")
	failAgentFileTaken = newFailure(http.StatusConflict, "agent_file_taken",
		"There is already a file for this agent, and it cannot be read. Repair or delete the file, or use another name.")
	failAgentInUse = newFailure(http.StatusConflict, "agent_in_use",
		"A workflow uses this agent. Remove the agent from the workflow first.")
	failAgentSlug = newFailure(http.StatusUnprocessableEntity, "agent_slug_invalid",
		"The short name of an agent has 2 to 40 lower-case letters, digits and hyphens, like code-review.")
	failAgentTitleMissing = newFailure(http.StatusUnprocessableEntity, "agent_title_missing",
		"The agent has no title. Write one and save again.")
	failAgentHarness = newFailure(http.StatusUnprocessableEntity, "agent_harness_unknown",
		"The agent is set to run with a program that Wallfacer does not know. Choose one of those listed.")
	failAgentNotSaved = newFailure(http.StatusInternalServerError, "agent_not_saved",
		"The change to the agent could not be saved. Check its folder and the free space on the disk, then try again.")
	failAgentsNotReloaded = newFailure(http.StatusInternalServerError, "agents_not_reloaded",
		"The change is saved, but the agents could not be read again. Restart Wallfacer to use it.")
)

// AgentResponse is an agent as the console shows it. How the runner starts it,
// such as its mounts and the parser of its output, is not part of it.
//
//ts:export AgentDefinition
type AgentResponse struct {
	Slug               string   `json:"slug"`
	Title              string   `json:"title"`
	Description        string   `json:"description,omitempty"`
	Icon               string   `json:"icon,omitempty"` // the name of an icon of the console; none for the first letter of the title
	Capabilities       []string `json:"capabilities,omitempty"`
	Multiturn          bool     `json:"multiturn"`
	Model              string   `json:"model,omitempty"`
	Harness            string   `json:"harness,omitempty"`
	PromptTemplateName string   `json:"prompt_template_name,omitempty"`
	Builtin            bool     `json:"builtin"`
	EveryTask          bool     `json:"every_task,omitzero"`   // works for every task at its own time, and in no workflow
	PromptTmpl         string   `json:"prompt_tmpl,omitempty"` // only populated by GetAgent
}

func describeAgent(role agents.Role) AgentResponse {
	return AgentResponse{
		Slug:               role.Slug,
		Title:              role.Title,
		Description:        role.Description,
		Icon:               role.Icon,
		Capabilities:       role.Capabilities,
		Multiturn:          role.Multiturn,
		Model:              role.Model,
		Harness:            role.Harness,
		PromptTemplateName: role.PromptTemplateName,
		Builtin:            agents.IsBuiltin(role.Slug),
		EveryTask:          agents.IsHelper(role.Slug),
	}
}

// agentsRegistry returns the merged built-in + user-authored
// registry. Falls back to a built-in-only registry when the runner
// is not wired (test harnesses).
func (h *Handler) agentsRegistry() *agents.Registry {
	if h.runner != nil {
		if reg := h.runner.AgentsRegistry(); reg != nil {
			return reg
		}
	}
	return agents.NewBuiltinRegistry()
}

// ListAgents returns the merged agent catalog in registration order.
// User-authored agents that carry an inline PromptTmpl surface it on
// the list so the inline editor can prefill the textarea without a
// second round-trip. Built-in agents omit the prompt body; clients
// fetch those per-agent via GetAgent, which renders the embedded
// template from the prompts package.
func (h *Handler) ListAgents(w http.ResponseWriter, _ *http.Request) {
	roles := h.agentsRegistry().List()
	out := make([]AgentResponse, 0, len(roles))
	for _, role := range roles {
		resp := describeAgent(role)
		if role.PromptTmpl != "" {
			resp.PromptTmpl = role.PromptTmpl
		}
		out = append(out, resp)
	}
	reply.JSON(w, http.StatusOK, out)
}

// GetAgent returns one agent with the text of its prompt template.
func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	role, ok := h.agentsRegistry().Get(r.PathValue("slug"))
	if !ok {
		fail(w, r, failAgentNotFound, nil)
		return
	}

	resp := describeAgent(role)
	// User-authored agents can ship a custom prompt body inline on
	// the descriptor; when present it wins over the
	// PromptTemplateName lookup into the embedded prompts catalog.
	if role.PromptTmpl != "" {
		resp.PromptTmpl = role.PromptTmpl
	} else if role.PromptTemplateName != "" {
		content, _, err := h.runner.Prompts().Content(role.PromptTemplateName)
		if err == nil {
			resp.PromptTmpl = content
		}
	}
	reply.JSON(w, http.StatusOK, resp)
}

// agentWriteRequest is the body shape for POST/PUT /api/agents. Only
// the fields a user can safely edit are exposed; runner-private
// binding info (mount profile, parse function) stays built-in.
type agentWriteRequest struct {
	Slug               string   `json:"slug"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	Icon               string   `json:"icon"`
	PromptTemplateName string   `json:"prompt_template_name"`
	PromptTmpl         string   `json:"prompt_tmpl"`
	Capabilities       []string `json:"capabilities"`
	Multiturn          bool     `json:"multiturn"`
	Model              string   `json:"model"`
	Harness            string   `json:"harness"`
}

func (req agentWriteRequest) toRole() agents.Role {
	return agents.Role{
		Slug:               req.Slug,
		Title:              req.Title,
		Description:        req.Description,
		Icon:               req.Icon,
		PromptTemplateName: req.PromptTemplateName,
		PromptTmpl:         req.PromptTmpl,
		Capabilities:       req.Capabilities,
		Multiturn:          req.Multiturn,
		Model:              strings.TrimSpace(req.Model),
		Harness:            req.Harness,
	}
}

// refusal returns why the agent cannot be stored as it is, or nil.
func (req agentWriteRequest) refusal() *refusal {
	switch {
	case !sanitize.IsSlug(req.Slug):
		return &refusal{failure: failAgentSlug}
	case req.Title == "":
		return &refusal{failure: failAgentTitleMissing}
	case req.Harness != "" && !harness.ID(req.Harness).IsValid():
		return &refusal{failure: failAgentHarness, details: map[string]any{"harness": req.Harness}}
	}
	return nil
}

// CreateAgent stores a new agent of the user. Tasks that start from then on can
// use it.
func (h *Handler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[agentWriteRequest](w, r)
	if !ok {
		return
	}
	if _, taken := h.agentsRegistry().Get(req.Slug); taken {
		fail(w, r, failAgentExists, nil)
		return
	}
	h.saveAgent(w, r, *req, http.StatusCreated)
}

// UpdateAgent replaces an agent of the user. The slug in the address counts, so
// an agent cannot be renamed.
func (h *Handler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if agents.IsBuiltin(slug) {
		fail(w, r, failAgentBuiltIn, nil)
		return
	}
	if _, exists := h.agentsRegistry().Get(slug); !exists {
		fail(w, r, failAgentNotFound, nil)
		return
	}
	req, ok := decodeBody[agentWriteRequest](w, r)
	if !ok {
		return
	}
	req.Slug = slug
	h.saveAgent(w, r, *req, http.StatusOK)
}

// saveAgent stores the agent and answers with it and the given status.
func (h *Handler) saveAgent(w http.ResponseWriter, r *http.Request, req agentWriteRequest, status int) {
	if refused := req.refusal(); refused != nil {
		refused.answer(w, r)
		return
	}
	role := req.toRole()
	if err := agents.WriteUserAgent(h.runner.AgentsDir(), role); errors.Is(err, yamldir.ErrFileTaken) {
		fail(w, r, failAgentFileTaken, err)
		return
	} else if err != nil {
		fail(w, r, failAgentNotSaved, err)
		return
	}
	if err := h.runner.ReloadAgents(); err != nil {
		fail(w, r, failAgentsNotReloaded, err)
		return
	}
	reply.JSON(w, status, describeAgent(role))
}

// flowsWithAgent returns the names of the flows that have a step for the agent.
func (h *Handler) flowsWithAgent(slug string) []string {
	var names []string
	for _, f := range h.flowsRegistry().List() {
		if slices.ContainsFunc(f.Steps, func(s flow.Step) bool { return s.AgentSlug == slug }) {
			names = append(names, f.Name)
		}
	}
	return names
}

// DeleteAgent deletes an agent of the user, or its broken file. It is no error
// when there is none. An agent that a flow uses stays; the refusal names the
// flows in details.flows.
func (h *Handler) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if agents.IsBuiltin(slug) {
		fail(w, r, failAgentBuiltIn, nil)
		return
	}
	if flows := h.flowsWithAgent(slug); len(flows) > 0 {
		failWith(w, r, failAgentInUse, nil, map[string]any{"flows": flows})
		return
	}
	if err := agents.DeleteUserAgent(h.runner.AgentsDir(), slug); err != nil {
		fail(w, r, failAgentNotSaved, err)
		return
	}
	if err := h.runner.ReloadAgents(); err != nil {
		fail(w, r, failAgentsNotReloaded, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
