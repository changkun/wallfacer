// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"strings"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
)

// SendAgentMessage hands a message to the agent and answers 202. The reply is
// written in the background, see StreamAgentMessages. While the agent answers
// another message, this one waits for its turn.
func (b *Board) SendAgentMessage(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[core.MessageToChat](w, r)
	if !ok {
		return
	}
	id := cmp.Or(strings.TrimSpace(req.Thread), b.threadIDFromRequest(r))
	message, refused := b.CheckMessage(r.Context(), chats, id, req)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	outcome, refused := b.SendWithFiles(r.Context(), chats, message, req.Files)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusAccepted, chatOutcomeResponse{Status: outcome})
}

// TakeChatMessageBack removes a message that waits.
func (b *Board) TakeChatMessageBack(w http.ResponseWriter, r *http.Request) {
	chats, ok := b.requireChats(w, r)
	if !ok {
		return
	}
	chat := r.PathValue("id")
	taken, err := chats.TakeBack(chat, r.PathValue("message"))
	if err == nil {
		err = b.Store.Comments().TakeBack(taken.Comments)
	}
	if err != nil {
		refuse(w, r, core.ChatRefusal(err))
		return
	}
	b.AnswerNextMessage() // it may have held back those behind it
	reply.JSON(w, http.StatusOK, chatOutcomeResponse{Status: core.ChatTakenBack})
}
