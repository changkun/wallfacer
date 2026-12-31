// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
)

// GetChatStarts lists the ways to begin a chat that fit the folders or, with ?spec=, the spec.
func (b *Board) GetChatStarts(w http.ResponseWriter, r *http.Request) {
	about, ok := b.specOfRequest(w, r)
	switch {
	case !ok:
	case about == nil:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().Starts(b.WhatIsThere(r.Context())))
	default:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().StartsAbout(about))
	}
}

// GetAgentCommands lists the slash commands or, with ?spec=, those that fit the spec.
func (b *Board) GetAgentCommands(w http.ResponseWriter, r *http.Request) {
	about, ok := b.specOfRequest(w, r)
	switch {
	case !ok:
	case about == nil:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().Commands())
	default:
		reply.JSON(w, http.StatusOK, b.CommandRegistry().CommandsAbout(about))
	}
}

// specOfRequest returns the spec that ?spec= names, or nil without one. When there is no such
// spec the request is answered, with false.
func (b *Board) specOfRequest(w http.ResponseWriter, r *http.Request) (*spec.Spec, bool) {
	about := r.URL.Query().Get("spec")
	if about == "" {
		return nil, true
	}
	file, found := spec.Find(b.SpecPlaces(), about)
	if !found {
		fail(w, r, core.FailSpecNotFound, nil)
		return nil, false
	}
	s, err := file.Read()
	if err != nil { // the chat can be about how it is repaired
		return &spec.Spec{}, true
	}
	return s, true
}
