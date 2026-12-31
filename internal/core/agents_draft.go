// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"strings"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// AgentDraft is an agent that nobody has saved yet.
//
//ts:export AgentDraft
type AgentDraft struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	PromptTmpl   string   `json:"prompt_tmpl"`
	Capabilities []string `json:"capabilities"`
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

// WriteAgentDraft has an agent write what an agent for this purpose needs to be told.
func (b *Board) WriteAgentDraft(ctx context.Context, purpose string) (AgentDraft, error) {
	data := prompts.AgentData{Purpose: purpose}
	for _, role := range b.AgentsRegistry().List() {
		data.Taken = append(data.Taken, role.Title)
	}
	return ask.For(ctx, b.withoutTools(atwork.Piece{Kind: atwork.Draft}, store.SandboxActivityAgentDraft, false),
		func(wrong string) string { data.Wrong = wrong; return prompts.Default.Agent(data) }, readDraft)
}

func readDraft(text string) (AgentDraft, error) {
	d, err := ask.Decode[drafted](text)
	if err != nil {
		return AgentDraft{}, err
	}
	files, known := filesOf[d.Files]
	switch {
	case strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Instructions) == "":
		return AgentDraft{}, errors.New("the name or the instructions are empty")
	case !known:
		return AgentDraft{}, errors.New(`files is none of "change", "read" and "none"`)
	}
	return AgentDraft{
		Title: strings.TrimSpace(d.Name), Description: strings.TrimSpace(d.Description),
		PromptTmpl: strings.TrimSpace(d.Instructions), Capabilities: files,
	}, nil
}
