// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
)

// ListComments returns the comments on files of the workspace.
func (b *Board) ListComments(w http.ResponseWriter, r *http.Request) {
	answerComments(w, r, b.CommentsOnFiles(r.Context()))
}

// BeginComment stores a comment on lines of a file.
func (b *Board) BeginComment(w http.ResponseWriter, r *http.Request) {
	beginComment(w, r, b.CommentsOnFiles(r.Context()))
}

// AnswerComment adds what a person says below a comment.
func (b *Board) AnswerComment(w http.ResponseWriter, r *http.Request) {
	answerComment(w, r, b.CommentsOnFiles(r.Context()))
}

// ChangeComment resolves a comment, or changes one that no agent has yet.
func (b *Board) ChangeComment(w http.ResponseWriter, r *http.Request) {
	changeComment(w, r, b.CommentsOnFiles(r.Context()))
}

// SendComments gives comments on files to the agents that they are for.
func (b *Board) SendComments(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[core.CommentsToSend](w, r)
	if !ok {
		return
	}
	if refused := b.GiveComments(r.Context(), req); refused != nil {
		refuse(w, r, refused)
		return
	}
	answerComments(w, r, b.CommentsOnFiles(r.Context()))
}

// StreamComments tells a page when the comments on files of the workspace have changed.
func (b *Board) StreamComments(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	changed, stop := b.Store.WatchComments()
	defer stop()
	ofTeam, stopTeam := b.WatchTeam()
	defer stopTeam()
	stream.Flush()
	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			err = stream.Heartbeat()
		case <-changed:
			err = stream.JSON("comments", struct{}{})
		case <-ofTeam:
			err = stream.JSON("comments", struct{}{})
		}
		if err != nil {
			return
		}
	}
}
