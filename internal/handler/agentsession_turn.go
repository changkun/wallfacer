// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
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
	messageID    string
	message      string            // what the user typed
	files        []attachment.File // what came with it
	prompt       string            // what the agent is asked, built from message
	on           harness.Pick
	focusedSpec  string
	focusedTask  string // task named by the message
	pinnedTask   string // task the thread refines, empty when it plans specs
	specsBefore  []agentsession.SpecsSnapshot

	// The workspace group the message was sent in. The user may switch to
	// another one while the agent answers.
	store      *store.Store
	threads    *agentsession.Manager
	workspaces []string
	usageKey   string                                  // storage key of the group, which outlives a change of its folders
	shipping   func(folder string) shipchoice.Shipping // how work of a folder lands, as it is chosen now
	notes      string                                  // what the agent is told of the notes
}

// runAgentTurn asks the agent and stores its reply. An agent on another harness
// than the last one is asked with the conversation so far in the prompt, and so
// is one that no longer knows the session, once more.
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
	prompt, resume := t.prompt, session.KnownTo(t.on.Harness)
	if session.SessionID != "" && resume == "" {
		prompt = t.conversation.BuildHistoryContext() + prompt
	}
	raw := t.ask(ctx, prompt, resume)
	if agentsession.IsErrorResult(raw) && agentsession.IsStaleSessionError(raw) {
		slog.Warn("agent turn: stale session, asking again with the conversation so far", "thread", t.threadID)
		t.saveSession("")
		raw = t.ask(ctx, t.conversation.BuildHistoryContext()+t.prompt, "")
	}
	if t.Stopped() && !agentsession.HasResult(raw) {
		t.storeStoppedReply(raw)
		return
	}
	if agentsession.IsErrorResult(raw) {
		persistAgentFailure(t.conversation, raw, t.focusedSpec, t.focusedTask)
		return
	}
	h.persistAgentRoundUsage(t.usageKey, raw, t.on.Harness)
	h.storeAgentReply(ctx, t, raw)
}

// storeStoppedReply keeps what the agent had said when the turn was stopped, and
// says that it was.
func (t agentTurn) storeStoppedReply(raw []byte) {
	if text := agentsession.ExtractResultText(raw); text != "" {
		t.append(agentsession.Message{
			Role:        "assistant",
			Content:     text,
			Timestamp:   time.Now().UTC(),
			FocusedSpec: t.focusedSpec,
			FocusedTask: t.focusedTask,
			RawOutput:   string(raw),
		})
	}
	t.append(agentsession.Message{
		Role:        "system",
		Content:     replyStopped,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
	})
}

const replyStopped = "The reply was stopped before it was complete."

// ask runs the agent once and returns its output. A run that fails on its own
// ends in an error result, whether the agent wrote one or not.
func (t agentTurn) ask(ctx context.Context, prompt, resume string) []byte {
	asked := harness.Request{Prompt: prompt, Model: t.on.Model, SessionID: resume, Permission: harness.PermissionFull}
	if t.pinnedTask != "" {
		// The chat is about the prompt of the task, so the agent has no file to edit.
		asked.Permission = harness.PermissionReadOnly
	}
	res, err := t.Run(ctx, t.on.Harness, asked)
	raw := res.Stdout
	switch {
	case t.Stopped():
	case errors.Is(err, agentsession.ErrNotStarted):
		slog.Error("agent did not start", "thread", t.threadID, "error", err)
		return writeAgentFailure(t, "agent_launch_failed",
			"The agent could not start. Settings > Models shows what is missing.", err.Error())
	case err != nil || res.ExitCode != 0:
		slog.Error("agent exited non-zero", "thread", t.threadID, "code", res.ExitCode, "error", err,
			"stderr", sanitize.Truncate(string(res.Stderr), agentStderrLogRunes))
		if !agentsession.IsErrorResult(raw) {
			raw = append(raw, writeAgentFailure(t, "agent_exit_failed",
				"The agent stopped before completing its reply. Check its account in Settings > Models, then try again.",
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
		info.SessionID, info.Harness = id, t.on.Harness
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
	var round int
	var promptErr error
	if t.pinnedTask != "" {
		var prompt string
		if text, prompt = agentsession.SplitTaskPrompt(text); prompt != "" {
			round, promptErr = t.changePrompt(ctx, prompt)
		}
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
	if promptErr != nil {
		slog.Warn("agent turn: the reply did not become the task's prompt", "task", t.pinnedTask, "err", promptErr)
		t.append(agentsession.Message{
			Role:        "system",
			Content:     t.explainKeptPrompt(ctx),
			Timestamp:   time.Now().UTC(),
			FocusedTask: t.focusedTask,
		})
	}
	t.threads.Touch(t.threadID)
	h.maybeAutoTitleThread(ctx, t.threads, t.threadID, t.message)
}

// explainKeptPrompt says why the task still has the prompt it had when the
// message was sent.
func (t agentTurn) explainKeptPrompt(ctx context.Context) string {
	if refused := promptRefusal(ctx, t.store, t.pinnedTask); refused != nil {
		return refused.failure.Message()
	}
	return failChatPromptNotSaved.Message()
}

// changePrompt gives the task of the chat a new prompt and returns the number of
// the round.
func (t agentTurn) changePrompt(ctx context.Context, prompt string) (int, error) {
	id, err := uuid.Parse(t.pinnedTask)
	if err != nil {
		return 0, err
	}
	change, err := changeTaskPrompt(ctx, t.store, id, t.threadID, prompt)
	return change.Round, err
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
	if len(t.workspaces) > 0 {
		for _, m := range agentsession.CreateRequestedSpecs(t.workspaces[0], raw, t.focusedSpec, time.Now().UTC()) {
			t.append(m)
		}
	}

	var generate agentsession.CommitMessageGenerator
	if h.runner != nil {
		generate = h.runner.GenerateCommitMessage
	}
	round := 0
	for _, before := range t.specsBefore {
		n, err := before.CommitRound(ctx, agentsession.Round{Message: t.message, Reply: text, Thread: t.threadID}, generate)
		if err != nil {
			slog.Warn("planning commit failed", "workspace", before.Workspace, "err", err)
			continue
		}
		round = max(round, n)
		if n > 0 && t.shipping(before.Workspace).Land == shipchoice.LandPush {
			pushBranch(ctx, before.Workspace)
		}
	}
	return round
}

// pushBranch pushes the branch that a folder has checked out, once: what others do
// not get now goes along with the next work that lands. Where work goes through
// pull requests nothing is pushed past them.
func pushBranch(ctx context.Context, folder string) {
	branch, err := cmdexec.Git(folder, "branch", "--show-current").WithContext(ctx).Output()
	if err != nil || branch == "" || !gitutil.HasOriginRemote(folder) {
		return
	}
	if err := gitremote.Push(ctx, folder, "HEAD:refs/heads/"+gitbranch.Upstream(ctx, folder, branch)); err != nil {
		slog.Warn("the specs of a chat are not pushed", "folder", folder, "err", err)
	}
}

// maybeAutoTitleThread names an untitled ("Chat N") agent session from its
// opening user message, using the lightweight title model. It is a no-op when
// the thread already has a user/auto-assigned title, the runner is absent, or
// the message is blank. Runs inline on the caller's (already detached) exec
// goroutine; title generation carries its own timeout and never blocks the
// HTTP response.
func (h *Handler) maybeAutoTitleThread(ctx context.Context, tm *agentsession.Manager, threadID, firstMessage string) {
	if h.runner == nil || strings.TrimSpace(firstMessage) == "" {
		return
	}
	meta, err := tm.Meta(threadID)
	if err != nil || !agentsession.IsDefaultThreadName(meta.Name) {
		return
	}
	title, err := h.runner.GenerateAgentSessionTitle(ctx, firstMessage)
	if err != nil {
		slog.Warn("agent session auto-title failed", "thread", threadID, "err", err)
		return
	}
	if title == "" {
		return
	}
	if err := tm.Rename(threadID, title); err != nil {
		slog.Warn("agent session rename failed", "thread", threadID, "err", err)
	}
}

// persistAgentRoundUsage appends a record of one round, run on harness sb, to
// the agent-session usage log of the workspace group with the storage key
// groupKey. The record is attributed to sb. Token and cost figures are read only from a Claude round:
// agentsession.ExtractUsage parses Claude's stream-json result line, and the
// other harnesses' streams either lack a line it accepts or carry usage under
// different field names, so their rounds are recorded with zero usage rather
// than with figures read from the wrong fields. Failed rounds, a Claude round
// with no result line, and a missing key short-circuit
// silently. Append errors are logged so a persistence failure never fails the
// user-facing round.
func (h *Handler) persistAgentRoundUsage(groupKey string, raw []byte, sb harness.ID) {
	if agentsession.IsErrorResult(raw) {
		return
	}
	var usage agentsession.RoundUsage
	if sb == harness.Claude {
		parsed, ok := agentsession.ExtractUsage(raw)
		if !ok {
			return
		}
		usage = parsed
	}
	h.bookRound(groupKey, store.TurnUsageRecord{
		Timestamp:            time.Now().UTC(),
		InputTokens:          usage.InputTokens,
		OutputTokens:         usage.OutputTokens,
		CacheReadInputTokens: usage.CacheReadInputTokens,
		CacheCreationTokens:  usage.CacheCreationInputTokens,
		CostUSD:              usage.CostUSD,
		StopReason:           usage.StopReason,
		Sandbox:              sb,
		SubAgent:             store.SandboxActivityAgentSession,
	})
}

// bookRound puts what an agent has used without a task on the account of a workspace. A
// server without a folder for its settings keeps none.
func (h *Handler) bookRound(groupKey string, round store.TurnUsageRecord) {
	if groupKey == "" || h.configDir == "" {
		return
	}
	existing, _ := store.ReadAgentSessionUsage(h.configDir, groupKey, time.Time{})
	round.Turn = len(existing) + 1
	if err := store.AppendAgentSessionUsage(h.configDir, groupKey, round); err != nil {
		slog.Warn("agentsession: failed to append round usage", "error", err)
	}
}
