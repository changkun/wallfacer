// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/reply"
)

// DoChatChange does what the agent of a chat has asked for, for the person who presses, see
// [Board.doOnce].
func (b *Board) DoChatChange(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeOptionalBody[struct {
		Start bool `json:"start,omitzero"` // a task that is made, now or when what comes before it has landed
	}](w, r)
	if !ok {
		return
	}
	chat := r.PathValue("id")
	of, err := chats.Store(chat)
	if err != nil {
		chatRefusal(err).answer(w, r)
		return
	}
	done, refused := b.doOnce(r.Context(), chat, of, r.PathValue("change"), req.Start)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, done)
}
