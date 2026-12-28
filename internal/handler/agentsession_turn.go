// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/prompts"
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
	sent         agentsession.Outgoing
	message      string            // what the user typed
	files        []attachment.File // what came with it
	comments     []comments.Asked  // what it asks for at lines of files
	prompt       string            // what the agent is asked, built from message
	on           harness.Pick
	focusedSpec  string
	focusedTask  string // task named by the message
	pinnedTask   string // task the thread refines, empty when it plans specs
	specsBefore  []agentsession.SpecsSnapshot
	takeNewSpecs func() // gives the project the specs that the turn has written

	// The workspace group the message was sent in. The user may switch to
	// another one while the agent answers.
	store      *store.Store
	threads    *agentsession.Manager
	workspaces []string
	usageKey   string // storage key of the group, which outlives a change of its folders
	// lands says how the branch of a folder gets to others, as it is chosen now.
	lands   func(ctx context.Context, folder string) shipchoice.Land
	project string // what the agent is told of the project,
	notes   string // of the notes,
	tasks   string // and of the tasks that it has proposed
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
	defer t.answered()

	session, err := t.conversation.LoadSession()
	if err != nil {
		slog.Warn("agent turn: read the stored session; starting a new one", "thread", t.threadID, "err", err)
	}
	prompt, resume := t.prompt, session.KnownTo(t.on.Harness)
	if session.SessionID != "" && resume == "" {
		prompt = t.conversation.BuildHistoryContext() + prompt
	}
	reply := t.ask(ctx, prompt, resume)
	if resume != "" && !t.Stopped() && reply.Reason(string(reply.Stderr)) == harness.ReasonSessionLost {
		slog.Warn("agent turn: stale session, asking again with the conversation so far", "thread", t.threadID)
		t.saveSession("")
		reply = t.ask(ctx, t.conversation.BuildHistoryContext()+t.prompt, "")
	}
	if t.Stopped() && !reply.Ended {
		t.storeStoppedReply(reply)
		return
	}
	if reply.Failed {
		t.storeFailure(reply)
		return
	}
	h.bookReply(ctx, t, reply)
	h.storeAgentReply(ctx, t, reply)
}

// storeStoppedReply keeps what the agent had said when the turn was stopped, and
// says that it was.
func (t agentTurn) storeStoppedReply(reply *agentsession.Reply) {
	if text := reply.Words(); text != "" {
		t.append(agentsession.Message{
			Role:        "assistant",
			Content:     text,
			Timestamp:   time.Now().UTC(),
			FocusedSpec: t.focusedSpec,
			FocusedTask: t.focusedTask,
			Events:      reply.Events(),
		})
	}
	t.append(agentsession.Stopped(t.focusedSpec, t.focusedTask))
}

// answered says that nothing more comes of the message.
func (t agentTurn) answered() {
	if err := t.threads.Answered(t.sent.ID); err != nil {
		// The next start finds the reply in the chat and drops the message then.
		slog.Warn("chat: a message that was answered is still listed as being answered", "thread", t.threadID, "err", err)
	}
}

// storeFailure keeps why there is no reply, so that it is still seen when the chat is opened
// again.
func (t agentTurn) storeFailure(reply *agentsession.Reply) {
	t.append(agentsession.Message{
		Role:        "assistant",
		Content:     reply.Answer,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: t.focusedSpec,
		FocusedTask: t.focusedTask,
		Events:      reply.Events(),
	})
}

// ask runs the agent once. A run that fails on its own ends in an error, whether its program
// reported one or not.
func (t agentTurn) ask(ctx context.Context, prompt, resume string) *agentsession.Reply {
	asked := harness.Request{Prompt: prompt, Model: t.on.Model, SessionID: resume, Permission: harness.PermissionFull}
	if t.pinnedTask != "" {
		// The chat is about the prompt of the task, so the agent has no file to edit.
		asked.Permission = harness.PermissionReadOnly
	}
	reply, err := t.Run(ctx, t.on.Harness, asked)
	switch {
	case t.Stopped():
	case errors.Is(err, agentsession.ErrNotStarted):
		slog.Error("agent did not start", "thread", t.threadID, "error", err)
		reply.Fail("agent_launch_failed", "The agent could not start. Settings > Models shows what is missing.", err.Error())
	case err != nil || reply.ExitCode != 0:
		slog.Error("agent exited non-zero", "thread", t.threadID, "code", reply.ExitCode, "error", err,
			"stderr", sanitize.Truncate(string(reply.Stderr), agentStderrLogRunes))
		if !reply.Failed {
			reply.Fail("agent_exit_failed",
				"The agent stopped before completing its reply. Check its account in Settings > Models, then try again.",
				fmt.Sprintf("exit code %d: %v", reply.ExitCode, err))
		}
	}
	if reply.SessionID != "" {
		t.saveSession(reply.SessionID)
	}
	return reply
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
func (h *Handler) storeAgentReply(ctx context.Context, t agentTurn, reply *agentsession.Reply) {
	text := reply.Words()
	t.answerComments(text)
	var round int
	var promptErr error
	if t.pinnedTask != "" {
		var prompt string
		if text, prompt = agentsession.SplitTaskPrompt(text); prompt != "" {
			round, promptErr = t.changePrompt(ctx, prompt)
		}
	} else {
		round = h.applySpecRound(ctx, t, reply.Said, text)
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
		Events:      reply.Events(),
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
	h.maybeAutoTitleThread(ctx, t)
}

// answerComments puts what the agent says about comments into their threads. It has finished
// without a word on those of this message that it does not mention. The chat keeps the answer
// as it is.
func (t agentTurn) answerComments(text string) {
	asked, err := t.threads.Asked(t.threadID)
	if err == nil {
		_, said := comments.TakeAnswers(text, asked)
		answers := comments.ByThread(t.comments, nil)
		maps.Copy(answers, said)
		err = t.store.Comments().Answer(answers)
	}
	if err != nil {
		slog.Error("agent turn: keep what the agent says about comments", "thread", t.threadID, "err", err)
	}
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
func (h *Handler) applySpecRound(ctx context.Context, t agentTurn, said []string, text string) int {
	if len(t.workspaces) > 0 {
		for _, m := range agentsession.CreateRequestedSpecs(t.workspaces[0], said, t.focusedSpec, time.Now().UTC()) {
			t.append(m)
		}
	}

	t.takeNewSpecs()

	round := 0
	for _, before := range t.specsBefore {
		var generate agentsession.CommitMessageGenerator
		if h.runner != nil {
			generate = func(ctx context.Context, data prompts.CommitData) (string, error) {
				return h.runner.GenerateCommitMessage(ctx, before.Workspace, data)
			}
		}
		n, err := before.CommitRound(ctx, agentsession.Round{Message: comments.Say(t.message, t.comments), Reply: text, Thread: t.threadID}, generate)
		if err != nil {
			slog.Warn("planning commit failed", "workspace", before.Workspace, "err", err)
			continue
		}
		round = max(round, n)
		if n > 0 && t.lands(ctx, before.Workspace) == shipchoice.LandPush {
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
func (h *Handler) maybeAutoTitleThread(ctx context.Context, t agentTurn) {
	if h.runner == nil || strings.TrimSpace(t.message) == "" {
		return
	}
	meta, err := t.threads.Meta(t.threadID)
	if err != nil || !agentsession.IsDefaultThreadName(meta.Name) {
		return
	}
	title := h.commandRegistry.Said(t.message)
	if title == t.message { // nothing but a command has a name already
		if title, err = h.runner.GenerateAgentSessionTitle(ctx, t.workspaces, t.message); err != nil {
			slog.Warn("agent session auto-title failed", "thread", t.threadID, "err", err)
			return
		}
	}
	if title == "" {
		return
	}
	if err := t.threads.Rename(t.threadID, title); err != nil {
		slog.Warn("agent session rename failed", "thread", t.threadID, "err", err)
	}
}

// bookReply puts what a reply has used on the account of the workspace. A program that reports
// no use leaves a record without any, which still counts the reply.
func (h *Handler) bookReply(ctx context.Context, t agentTurn, reply *agentsession.Reply) {
	if !reply.Ended {
		return
	}
	h.bookRound(ctx, t.usageKey, t.workspaces, store.TurnUsageRecord{
		Timestamp:            time.Now().UTC(),
		InputTokens:          reply.Usage.InputTokens,
		OutputTokens:         reply.Usage.OutputTokens,
		CacheReadInputTokens: reply.Usage.CacheReadTokens,
		CacheCreationTokens:  reply.Usage.CacheCreationTokens,
		CostUSD:              reply.Usage.CostUSD,
		StopReason:           reply.StopReason,
		Sandbox:              t.on.Harness,
		SubAgent:             store.SandboxActivityAgentSession,
	})
}

// bookRound puts what an agent has used without a task on the account of a workspace, and
// of the organization with rules for its folders. A server without a folder for its settings
// keeps none.
func (h *Handler) bookRound(ctx context.Context, groupKey string, folders []string, round store.TurnUsageRecord) {
	h.spend(ctx, round.Usage(), folders...)
	if groupKey == "" || h.configDir == "" {
		return
	}
	existing, _ := store.ReadAgentSessionUsage(h.configDir, groupKey, time.Time{})
	round.Turn = len(existing) + 1
	if err := store.AppendAgentSessionUsage(h.configDir, groupKey, round); err != nil {
		slog.Warn("agentsession: failed to append round usage", "error", err)
	}
}
