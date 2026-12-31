// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failAgentPurpose = failure.New(failure.Unprocessable, "agent_purpose_missing",
		"Enter the purpose of the agent.")
	failAgentNotDrafted = failure.New(failure.Upstream, "agent_not_drafted",
		"The agent could not be generated. Try again, or start from scratch.")
)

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
	draft, err := b.WriteAgentDraft(r.Context(), purpose)
	if err != nil {
		failWith(w, r, failAgentNotDrafted, err, map[string]any{"problem": ask.ProblemOf(err)})
		return
	}
	reply.JSON(w, http.StatusOK, draft)
}
