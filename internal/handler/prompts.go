// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"os"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failPromptNotFound = failure.New(failure.NotFound, "prompt_not_found",
		"These instructions were not found.")
	failPromptInvalid = failure.New(failure.Unprocessable, "prompt_invalid",
		"A placeholder in the instructions is not valid. Correct it and save again.")
	failPromptUnreadable = failure.New(failure.Fault, "prompt_unreadable",
		"Your version of the instructions could not be read. See the server log.")
	failPromptNotSaved = failure.New(failure.Fault, "prompt_not_saved",
		"The instructions could not be saved. See the server log.")
	failPromptNotChanged = failure.New(failure.NotFound, "prompt_not_changed",
		"These instructions are already the default.")
)

// failPrompt answers a request whose prompt could not be used. An error that is
// not about its name is answered with otherwise.
func failPrompt(w http.ResponseWriter, r *http.Request, err error, otherwise failure.Failure) {
	if errors.Is(err, prompts.ErrUnknownTemplate) {
		otherwise = failPromptNotFound
	}
	fail(w, r, otherwise, err)
}

// systemPromptResponse is a prompt that Wallfacer gives to its agents.
//
//ts:export SystemPrompt
type systemPromptResponse struct {
	Name        string `json:"name"`
	HasOverride bool   `json:"has_override"` // the user has their own version
	Content     string `json:"content"`      // that version, or the original
}

// ListSystemPrompts returns all prompts of Wallfacer.
func (h *Handler) ListSystemPrompts(w http.ResponseWriter, r *http.Request) {
	mgr := h.Runner.Prompts()
	names := mgr.KnownNames()
	result := make([]systemPromptResponse, 0, len(names))
	for _, name := range names {
		content, hasOverride, err := mgr.Content(name)
		if err != nil {
			failPrompt(w, r, err, failPromptUnreadable)
			return
		}
		result = append(result, systemPromptResponse{Name: name, HasOverride: hasOverride, Content: content})
	}
	reply.JSON(w, http.StatusOK, result)
}

// GetSystemPrompt returns one prompt.
func (h *Handler) GetSystemPrompt(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	content, hasOverride, err := h.Runner.Prompts().Content(name)
	if err != nil {
		failPrompt(w, r, err, failPromptUnreadable)
		return
	}
	reply.JSON(w, http.StatusOK, systemPromptResponse{Name: name, HasOverride: hasOverride, Content: content})
}

type updatePromptRequest struct {
	Content string `json:"content"`
}

// UpdateSystemPrompt stores the user's own version of a prompt. The answer to one
// with a mistake has the message of the template parser in details.reason.
func (h *Handler) UpdateSystemPrompt(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	req, ok := decodeBody[updatePromptRequest](w, r)
	if !ok {
		return
	}
	mgr := h.Runner.Prompts()
	if err := mgr.Validate(name, req.Content); err != nil {
		failPrompt(w, r, err, failPromptInvalid)
		return
	}
	if err := mgr.WriteOverride(name, req.Content); err != nil {
		fail(w, r, failPromptNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// DeleteSystemPrompt goes back to the original prompt.
func (h *Handler) DeleteSystemPrompt(w http.ResponseWriter, r *http.Request) {
	err := h.Runner.Prompts().DeleteOverride(r.PathValue("name"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		fail(w, r, failPromptNotChanged, nil)
	case err != nil:
		failPrompt(w, r, err, failPromptNotSaved)
	default:
		reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
	}
}
