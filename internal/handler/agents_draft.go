// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failAgentPurpose = newFailure(http.StatusUnprocessableEntity, "agent_purpose_missing",
		"Enter the purpose of the agent.")
	failAgentNotDrafted = newFailure(http.StatusBadGateway, "agent_not_drafted",
		"The agent could not be generated. Try again, or start from scratch.")
)

// agentDraft is an agent that nobody has saved yet.
//
//ts:export AgentDraft
type agentDraft struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	PromptTmpl   string   `json:"prompt_tmpl"`
	Capabilities []string `json:"capabilities"`
}

// DraftAgent has an agent describe a new one from what a person wants it to be good at. The
// answer says in details.problem why there is none.
func (b *Board) DraftAgent(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Purpose string `json:"purpose"`
	}](w, r)
	if !ok {
		return
	}
	purpose := strings.TrimSpace(req.Purpose)
	if purpose == "" {
		fail(w, r, failAgentPurpose, nil)
		return
	}
	draft, err := b.draftAgent(r.Context(), purpose)
	if err != nil {
		failWith(w, r, failAgentNotDrafted, err, map[string]any{"problem": ask.ProblemOf(err)})
		return
	}
	reply.JSON(w, http.StatusOK, draft)
}

// drafted is the form in which an agent describes another one.
type drafted struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Instructions string `json:"instructions"`
	Files        string `json:"files"`
}

// filesOf has what an agent asks for, by what the draft says about files.
var filesOf = map[string][]string{
	"change": {agents.CapWorkspaceWrite}, "read": {agents.CapWorkspaceRead}, "none": {},
}

// draftAgent has an agent write what an agent for this purpose needs to be told.
func (b *Board) draftAgent(ctx context.Context, purpose string) (agentDraft, error) {
	data := prompts.AgentData{Purpose: purpose}
	for _, role := range b.agentsRegistry().List() {
		data.Taken = append(data.Taken, role.Title)
	}
	return ask.For(ctx, b.withoutTools(atwork.Piece{Kind: atwork.Draft}, store.SandboxActivityAgentDraft, false),
		func(wrong string) string { data.Wrong = wrong; return prompts.Default.Agent(data) }, readDraft)
}

func readDraft(text string) (agentDraft, error) {
	d, err := ask.Decode[drafted](text)
	if err != nil {
		return agentDraft{}, err
	}
	files, known := filesOf[d.Files]
	switch {
	case strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Instructions) == "":
		return agentDraft{}, errors.New("the name or the instructions are empty")
	case !known:
		return agentDraft{}, errors.New(`files is none of "change", "read" and "none"`)
	}
	return agentDraft{
		Title: strings.TrimSpace(d.Name), Description: strings.TrimSpace(d.Description),
		PromptTmpl: strings.TrimSpace(d.Instructions), Capabilities: files,
	}, nil
}
