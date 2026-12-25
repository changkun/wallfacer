// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/spec"
)

var (
	failChatMessageEmpty = newFailure(http.StatusBadRequest, "chat_message_empty",
		"The message is empty. Write something first.")
	failChatTwoSubjects = newFailure(http.StatusUnprocessableEntity, "chat_two_subjects",
		"A message can be about a spec or about a task, but not about both.")
	failChatHarness = newFailure(http.StatusUnprocessableEntity, "chat_harness_unavailable",
		"This harness works on tasks only and cannot answer in a chat. Choose another one.")
	failChatAboutTask = newFailure(http.StatusConflict, "chat_about_task",
		"This chat is about a task. Start a new chat to work on specs.")
	failChatAboutSpecs = newFailure(http.StatusConflict, "chat_about_specs",
		"This chat is about specs. Start a new chat to work on a task.")
	failChatSpecWithoutTitle = newFailure(http.StatusBadRequest, "chat_spec_without_title",
		"The new spec needs a title with at least one letter or digit. Write it after the command.")
	failChatSpecCommand = newFailure(http.StatusBadRequest, "chat_spec_command_invalid",
		"The command does not describe a spec that can be created. Check its path, status and effort.")
)

type sendMessageRequest struct {
	Message     string `json:"message"`
	FocusedSpec string `json:"focused_spec"` // what the message is about,
	FocusedTask string `json:"focused_task"` // at most one of the two
	Thread      string `json:"thread"`       // else ?thread=, else the active chat
	Harness     string `json:"harness"`      // else the default one
}

// SendAgentMessage hands a message to the agent and answers 202. The reply is
// written in the background, see StreamAgentMessages.
func (h *Handler) SendAgentMessage(w http.ResponseWriter, r *http.Request) {
	chats, ok := h.requireChats(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[sendMessageRequest](w, r)
	if !ok {
		return
	}
	id := cmp.Or(strings.TrimSpace(req.Thread), h.threadIDFromRequest(r))
	if h.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	if refused := h.startTurn(r.Context(), chats, id, req); refused != nil {
		refused.answer(w, r)
		return
	}
	httpjson.Write(w, http.StatusAccepted, chatOutcomeResponse{Status: chatAccepted})
}

// startTurn stores the message and has the agent answer it in the background.
// Nothing is stored when it returns a refusal.
func (h *Handler) startTurn(ctx context.Context, chats *agentsession.Manager, id string, req *sendMessageRequest) *refusal {
	switch {
	case strings.TrimSpace(req.Message) == "":
		return &refusal{failure: failChatMessageEmpty}
	case req.FocusedSpec != "" && req.FocusedTask != "":
		return &refusal{failure: failChatTwoSubjects}
	case harness.InProcess(harness.ID(req.Harness)):
		return &refusal{failure: failChatHarness}
	}
	task, refused := h.findChatTask(ctx, req.FocusedTask)
	if refused != nil {
		return refused
	}
	conversation, err := chats.Store(id)
	if err != nil {
		return chatRefusal(err)
	}

	// What follows reads and changes the chat, so it needs the turn first.
	turn, free := h.agentSession.Begin(id)
	if !free {
		busy := &refusal{failure: failChatBusy}
		if other := h.agentSession.BusyThreadID(); !h.chatHiddenFrom(ctx, other) {
			busy.details = map[string]any{"thread_id": other}
		}
		return busy
	}
	accepted := false
	defer func() {
		if !accepted {
			turn.End()
		}
	}()
	tasks, _ := h.currentStore()
	t := agentTurn{
		Turn:         turn,
		conversation: conversation,
		threadID:     id,
		message:      req.Message,
		harness:      harness.DefaultFrom(req.Harness),
		focusedSpec:  req.FocusedSpec,
		focusedTask:  task,
		store:        tasks,
		threads:      chats,
		workspaces:   h.currentWorkspaces(),
		usageKey:     h.activeDataKey(),
	}
	if refused := h.prepareTurn(ctx, &t); refused != nil {
		return refused
	}

	accepted = true
	// The turn outlives the request, whose context ends with the response.
	turnCtx := context.WithoutCancel(ctx)
	h.goBackground("agent-turn", func() { h.runAgentTurn(turnCtx, t) })
	return nil
}

// findChatTask returns the id of the task that a chat is to be about, or the
// empty string when none is named.
func (h *Handler) findChatTask(ctx context.Context, named string) (string, *refusal) {
	named = strings.TrimSpace(named)
	if named == "" {
		return "", nil
	}
	id, err := uuid.Parse(named)
	if err != nil {
		return "", &refusal{failure: failInvalidID, cause: err}
	}
	tasks, ok := h.currentStore()
	if !ok {
		return "", &refusal{failure: failNoWorkspace}
	}
	if _, ok := tasks.FindTask(ctx, principalFrom(ctx), id); !ok {
		return "", &refusal{failure: failTaskNotFound}
	}
	return id.String(), nil
}

// prepareTurn checks that the chat takes the message, builds what the agent is
// asked and stores the message.
func (h *Handler) prepareTurn(ctx context.Context, t *agentTurn) *refusal {
	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("chat: read the stored session; the chat goes on without it", "thread", t.threadID, "err", err)
	}
	switch {
	case session.FocusedTask != "" && t.focusedSpec != "":
		return &refusal{failure: failChatAboutTask}
	case session.FocusedSpec != "" && t.focusedTask != "":
		return &refusal{failure: failChatAboutSpecs}
	}
	t.pinnedTask = cmp.Or(session.FocusedTask, t.focusedTask)
	if t.pinnedTask != "" {
		if t.store == nil {
			return &refusal{failure: failNoWorkspace}
		}
		if refused := promptRefusal(ctx, t.store, t.pinnedTask); refused != nil {
			return refused
		}
	}

	h.agentSession.Start()
	message := agentsession.Message{
		Role:        "user",
		Content:     t.message,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
	}
	t.specsBefore = agentsession.SnapshotSpecs(ctx, t.workspaces)
	notice, refused := h.buildPrompt(ctx, t)
	if refused != nil {
		return refused
	}

	// The first message decides what the chat is about, also when the agent
	// fails to answer it.
	if session.FocusedTask == "" && session.FocusedSpec == "" && message.FocusedSpec+message.FocusedTask != "" {
		session.FocusedSpec, session.FocusedTask = message.FocusedSpec, message.FocusedTask
		if err := t.conversation.SaveSession(session); err != nil {
			return &refusal{failure: failChatNotSaved, cause: err}
		}
	}
	if err := t.conversation.AppendMessage(message); err != nil {
		return &refusal{failure: failChatNotSaved, cause: err}
	}
	t.threads.Touch(t.threadID)
	if notice != nil {
		t.append(*notice)
	}
	return nil
}

// buildPrompt turns the message into what the agent is asked. A command that
// names a new spec creates it, and the turn is about that spec from then on. The
// notice is for the chat, when the spec could not be listed.
func (h *Handler) buildPrompt(ctx context.Context, t *agentTurn) (notice *agentsession.Message, refused *refusal) {
	t.prompt = t.message
	if expanded, ok := h.commandRegistry.Expand(t.message, t.focusedSpec); ok {
		t.prompt = expanded
	}
	if strings.HasPrefix(strings.TrimSpace(t.prompt), "/spec-new") {
		if t.pinnedTask != "" {
			return nil, &refusal{failure: failChatAboutTask}
		}
		if notice, refused = t.createNamedSpec(); refused != nil {
			return nil, refused
		}
	} else if t.focusedSpec != "" && !strings.HasPrefix(strings.TrimSpace(t.message), "/") {
		// A command names the spec in its own words.
		t.prompt = specLine(t.focusedSpec) + t.prompt
	}

	if t.pinnedTask == "" {
		t.prompt = agentsession.AssemblePrompt(h.runner.Prompts(), t.workspaces, t.focusedSpec, t.prompt)
	} else if about := taskInstructions(ctx, h.runner.Prompts(), t.store, t.pinnedTask); about != "" {
		t.prompt = about + "\n\n" + t.prompt
	}
	return notice, nil
}

// createNamedSpec creates the spec that the prompt asks for in its first line,
// so that the agent finds it.
func (t *agentTurn) createNamedSpec() (notice *agentsession.Message, refused *refusal) {
	if len(t.workspaces) == 0 {
		return nil, &refusal{failure: failNoWorkspace}
	}
	now := time.Now().UTC()
	rest, path, err := agentsession.CreateNamedSpec(t.prompt, t.workspaces[0], now)
	switch {
	case err != nil && path != "":
		notice = &agentsession.Message{
			Role:        "system",
			Content:     agentsession.DirectiveProblem(path, err),
			Timestamp:   now,
			FocusedSpec: path,
		}
	case errors.Is(err, agentsession.ErrSpecWithoutTitle):
		return nil, &refusal{failure: failChatSpecWithoutTitle}
	case errors.Is(err, spec.ErrNotWritten):
		return nil, &refusal{failure: failSpecNotSaved, cause: err}
	case err != nil:
		return nil, &refusal{failure: failChatSpecCommand, cause: err}
	}
	t.prompt = specLine(path) + rest
	t.focusedSpec = cmp.Or(t.focusedSpec, path)
	return notice, nil
}

func specLine(path string) string { return "[Focused spec: " + path + "]\n\n" }
