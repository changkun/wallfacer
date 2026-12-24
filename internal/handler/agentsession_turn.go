// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// agentStderrLogRunes bounds the stderr excerpt logged when an agent exits
// non-zero: enough to identify a crash or an auth failure, not the whole stream.
const agentStderrLogRunes = 2000

// agentTurn is one accepted message on its way to a stored reply.
type agentTurn struct {
	*agentsession.Turn
	conversation *agentsession.ConversationStore
	threadID     string
	message      string // what the user typed
	prompt       string // what the agent is asked, built from message
	harness      harness.ID
	focusedSpec  string
	focusedTask  string // task named by the message
	pinnedTask   string // task the thread refines, empty when it plans specs
	specsBefore  []specsSnapshot

	// The workspace group the message was sent in. The user may switch to
	// another one while the agent answers.
	store      *store.Store
	threads    *agentsession.Manager
	workspaces []string
	usageKey   string // storage key of the group, which outlives a change of its folders
}

// runAgentTurn asks the agent and stores its reply. When the harness no longer
// knows the session, it asks once more with the conversation so far in the
// prompt.
func (h *Handler) runAgentTurn(ctx context.Context, t agentTurn) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("agent turn panicked", "recover", rec)
		}
	}()
	defer t.End()

	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("agent turn: read the stored session; starting a new one", "thread", t.threadID, "err", err)
	}
	raw := t.ask(ctx, t.prompt, session.SessionID)
	if agentsession.IsErrorResult(raw) && agentsession.IsStaleSessionError(raw) {
		slog.Warn("agent turn: stale session, asking again with the conversation so far", "thread", t.threadID)
		t.saveSession("")
		raw = t.ask(ctx, t.conversation.BuildHistoryContext()+t.prompt, "")
	}
	if agentsession.IsErrorResult(raw) {
		persistAgentFailure(t.conversation, raw, t.focusedSpec, t.focusedTask)
		return
	}
	h.persistAgentRoundUsage(t.usageKey, raw, t.harness)
	h.storeAgentReply(ctx, t, raw)
}

// ask runs the agent once and returns its output. A run that fails ends in an
// error result, whether the agent wrote one or not.
func (t agentTurn) ask(ctx context.Context, prompt, resume string) []byte {
	cmd := []string{"-p", prompt, "--verbose", "--output-format", "stream-json"}
	if t.pinnedTask != "" {
		// The reply becomes the task's prompt, so the agent has no file to edit.
		cmd = append(cmd, "--disallowedTools", "Write,Edit,MultiEdit,NotebookEdit")
	}
	if resume != "" {
		cmd = append(cmd, "--resume", resume)
	}
	res, err := t.Run(ctx, cmd, t.harness)
	raw := res.Stdout
	switch {
	case errors.Is(err, agentsession.ErrNotStarted):
		slog.Error("agent did not start", "thread", t.threadID, "error", err)
		return writeAgentFailure(t, "agent_launch_failed",
			"The agent could not start. Check the selected harness and credentials in Settings.", err.Error())
	case err != nil || res.ExitCode != 0:
		slog.Error("agent exited non-zero", "thread", t.threadID, "code", res.ExitCode, "error", err,
			"stderr", sanitize.Truncate(string(res.Stderr), agentStderrLogRunes))
		if !agentsession.IsErrorResult(raw) {
			raw = append(raw, writeAgentFailure(t, "agent_exit_failed",
				"The agent stopped before completing its reply. Check harness credentials in Settings and try again.",
				fmt.Sprintf("exit code %d: %v", res.ExitCode, err))...)
		}
	}
	if id := agentsession.ExtractSessionID(raw); id != "" {
		t.saveSession(id)
	}
	return raw
}

// saveSession stores the session the next message resumes, or that there is
// none, and keeps what the thread is pinned to. A message about a spec moves
// the pin to it.
func (t agentTurn) saveSession(id string) {
	info, err := t.conversation.LoadSession()
	if err == nil {
		info.SessionID = id
		info.LastActive = time.Now().UTC()
		if t.focusedSpec != "" {
			info.FocusedSpec = t.focusedSpec
		}
		err = t.conversation.SaveSession(info)
	}
	if err != nil {
		slog.Warn("agent turn: store the session; the next message starts without it", "thread", t.threadID, "err", err)
	}
}

// storeAgentReply applies the reply to the task or the specs the thread is
// about, and adds it to the conversation.
func (h *Handler) storeAgentReply(ctx context.Context, t agentTurn, raw []byte) {
	text := agentsession.ExtractResultText(raw)
	round := 0
	if t.pinnedTask != "" && text != "" {
		round = applyTaskPromptRound(ctx, t.store, t.pinnedTask, t.threadID, text)
	} else {
		round = h.applySpecRound(ctx, t, raw, text)
	}
	if text == "" {
		return
	}
	t.append(agentsession.Message{
		Role:        "assistant",
		Content:     text,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
		RawOutput:   string(raw),
		PlanRound:   round,
	})
	t.threads.Touch(t.threadID)
	h.maybeAutoTitleThread(ctx, t.threads, t.threadID, t.message)
}

func (t agentTurn) append(m agentsession.Message) {
	if err := t.conversation.AppendMessage(m); err != nil {
		slog.Error("agent turn: store a message", "thread", t.threadID, "role", m.Role, "err", err)
	}
}

// applySpecRound creates the specs the reply asks for and commits every spec
// the round wrote, one commit per workspace. It returns the number of the round,
// or 0 when no spec changed.
func (h *Handler) applySpecRound(ctx context.Context, t agentTurn, raw []byte, text string) int {
	scanner := &DirectiveScanner{}
	for _, line := range extractAssistantLines(raw) {
		scanner.ScanLine(line)
	}
	if directives := scanner.Directives(); len(directives) > 0 {
		for _, m := range processDirectives(firstWorkspace(t.workspaces), directives, t.focusedSpec, time.Now().UTC()) {
			t.append(m)
		}
	}

	var generate commitMessageGenerator
	if h.runner != nil {
		generate = h.runner.GenerateCommitMessage
	}
	round := 0
	for _, before := range t.specsBefore {
		files, err := before.files.Written(ctx, before.workspace)
		n := 0
		if err == nil {
			n, err = commitPlanningRound(ctx, before.workspace, files, t.message, text, generate, t.threadID)
		}
		if err != nil {
			slog.Warn("planning commit failed", "workspace", before.workspace, "err", err)
			continue
		}
		round = max(round, n)
		if n > 0 && h.runner != nil {
			h.runner.MaybeAutoPushWorkspace(ctx, before.workspace)
		}
	}
	return round
}

// firstWorkspace returns the workspace new specs are created in.
func firstWorkspace(workspaces []string) string {
	if len(workspaces) == 0 {
		return ""
	}
	return workspaces[0]
}
