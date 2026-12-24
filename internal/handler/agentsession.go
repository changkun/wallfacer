// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// selectSpecSystemPrompt returns the spec-mode prompt prefix
// appropriate for the current workspace state: the "empty" variant when
// no non-archived parseable specs exist across any mounted workspace,
// the "nonempty" variant otherwise. Evaluated per-turn (not cached)
// so archiving or unarchiving a spec takes effect on the very next
// message.
//
// Archived specs do not count toward the non-empty condition: a repo
// where every spec has been archived still reads as "empty" from the
// agent's perspective, keeping the `/spec-new` encouragement active.
// Unparseable spec files (broken frontmatter) are silently dropped by
// BuildTree and therefore also don't count, which matches the
// chat-first-mode spec's definition of an "effectively empty" tree.
func selectSpecSystemPrompt(workspaces []string) string {
	for _, ws := range workspaces {
		tree, err := spec.BuildTree(filepath.Join(ws, "specs"))
		if err != nil {
			// BuildTree already returns (empty tree, nil) when specs/ is
			// absent (os.IsNotExist), so any error here is a genuine I/O
			// failure (permission denied, EIO, etc.). Defaulting to the
			// empty-variant prompt would falsely signal "no specs" and
			// invite the agent to scaffold against an unknown tree —
			// safer to assume non-empty and surface the failure in logs.
			slog.Warn("agentsession: spec tree read failed; defaulting to nonempty prompt",
				"workspace", ws, "err", err)
			return prompts.SpecSystemNonempty()
		}
		for _, node := range tree.All {
			if node.Value == nil {
				continue
			}
			if node.Value.Status == spec.StatusArchived {
				continue
			}
			return prompts.SpecSystemNonempty()
		}
	}
	return prompts.SpecSystemEmpty()
}

// assembleAgentPrompt layers the per-turn system prompts on top of
// the (already user-message-shaped) base. Final layout:
//
//	[spec_system][archivedSpecGuard][base]
//
// archivedSpecGuard sits closest to the base because its rail
// ("don't write to this archived spec") is most relevant the moment
// the model reads the user's request. The spec_system prompt wraps
// the whole turn from the outside. Empty layers are skipped, so an
// unfocused or non-archived spec produces just [spec_system][base].
func assembleAgentPrompt(workspaces []string, focusedSpec, base string) string {
	out := base
	if guard := archivedSpecGuard(workspaces, focusedSpec); guard != "" {
		out = guard + out
	}
	if prefix := selectSpecSystemPrompt(workspaces); prefix != "" {
		out = prefix + "\n\n" + out
	}
	return out
}

// archivedSpecGuard returns a system-prompt prefix to prepend when the focused
// spec is archived, instructing the chat agent to refuse writes. Returns the
// empty string when the spec is not archived or cannot be resolved.
func archivedSpecGuard(workspaces []string, focusedSpec string) string {
	if focusedSpec == "" {
		return ""
	}
	abs := findSpecFile(workspaces, focusedSpec)
	if abs == "" {
		return ""
	}
	s, err := spec.ParseFile(abs)
	if err != nil || s == nil {
		return ""
	}
	if s.Status != spec.StatusArchived {
		return ""
	}
	return "This spec is archived and read-only, so do not write to or modify it. " +
		"If the user asks for changes, tell them to unarchive the spec first " +
		"(Unarchive button in the focused view).\n\n"
}

// applyTaskPromptRound makes the agent's reply the prompt of the task and
// records the round in the task's history. It returns the number of the round.
func applyTaskPromptRound(ctx context.Context, s *store.Store, pinnedTaskID, threadID, newPrompt string) (int, error) {
	taskUUID, err := uuid.Parse(pinnedTaskID)
	if err != nil {
		return 0, err
	}
	events, err := s.GetEvents(ctx, taskUUID)
	if err != nil {
		return 0, fmt.Errorf("read the events of the task: %w", err)
	}
	round := 1
	for _, ev := range events {
		if ev.EventType == store.EventTypePromptRound {
			round++
		}
	}
	newPrompt = strings.TrimSpace(newPrompt)
	if newPrompt == "" {
		return 0, errors.New("the reply is blank")
	}
	prevPrompt, resumeHint, err := s.UpdateTaskPromptDirect(ctx, taskUUID, newPrompt)
	if err != nil {
		return 0, err
	}
	payload := store.NewPromptRoundEvent(threadID, round, prevPrompt, newPrompt, resumeHint)
	if err := s.InsertEvent(ctx, taskUUID, store.EventTypePromptRound, payload); err != nil {
		slog.Warn("task-mode: insert prompt_round event", "task", pinnedTaskID, "err", err)
	}
	return round, nil
}

// buildTaskModeSystemPrompt renders the task-prompt refinement system prompt
// for the pinned task UUID. Returns empty when the task cannot be resolved
// (non-fatal: the turn still runs with the user message as context).
func (h *Handler) buildTaskModeSystemPrompt(ctx context.Context, taskID string) string {
	s, ok := h.currentStore()
	if !ok {
		return ""
	}
	taskUUID, err := uuid.Parse(taskID)
	if err != nil {
		return ""
	}
	task, err := s.GetTask(ctx, taskUUID)
	if err != nil {
		return ""
	}
	now := time.Now().UTC()
	ageDays := int(math.Round(now.Sub(task.CreatedAt).Hours() / 24))
	d := prompts.RefinementData{
		CreatedAt: task.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
		Today:     now.Format("2006-01-02"),
		AgeDays:   ageDays,
		Status:    string(task.Status),
		Prompt:    task.Prompt,
	}
	return prompts.TaskPromptRefine(d)
}

// GetAgentSessionStatus reports whether the agent session is running.
func (h *Handler) GetAgentSessionStatus(w http.ResponseWriter, _ *http.Request) {
	running := false
	if h.agentSession != nil {
		running = h.agentSession.IsRunning()
	}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"running": running,
	})
}

// StartAgentSession starts the agent session container.
// If already running, returns 200 with running=true (idempotent).
func (h *Handler) StartAgentSession(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	if h.agentSession == nil {
		http.Error(w, "agent session not configured", http.StatusServiceUnavailable)
		return
	}
	if h.agentSession.IsRunning() {
		httpjson.Write(w, http.StatusOK, map[string]any{"running": true})
		return
	}
	if err := h.agentSession.Start(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	httpjson.Write(w, http.StatusAccepted, map[string]any{"running": true})
}

// StopAgentSession stops the agent session container.
func (h *Handler) StopAgentSession(w http.ResponseWriter, _ *http.Request) {
	if h.agentSession != nil {
		h.agentSession.Stop()
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"stopped": true})
}

// GetAgentMessages returns the conversation history as a JSON array.
// Supports optional ?before=<RFC3339> for pagination. The `?thread=<id>`
// query parameter selects which thread's history is returned; when
// omitted, the currently active thread is used.
func (h *Handler) GetAgentMessages(w http.ResponseWriter, r *http.Request) {
	// Hidden workspace: present an empty history, matching /api/config.
	if h.workspaceHiddenFromRequest(r) {
		httpjson.Write(w, http.StatusOK, []any{})
		return
	}
	cs := h.lookupThreadStore(h.threadIDFromRequest(r))
	if cs == nil {
		httpjson.Write(w, http.StatusOK, []any{})
		return
	}

	msgs, err := cs.Messages()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if msgs == nil {
		msgs = []agentsession.Message{}
	}

	// Optional pagination: filter messages before a given timestamp.
	if before := r.URL.Query().Get("before"); before != "" {
		t, parseErr := time.Parse(time.RFC3339Nano, before)
		if parseErr != nil {
			http.Error(w, "invalid before timestamp", http.StatusBadRequest)
			return
		}
		filtered := make([]agentsession.Message, 0, len(msgs))
		for _, m := range msgs {
			if m.Timestamp.Before(t) {
				filtered = append(filtered, m)
			}
		}
		msgs = filtered
	}

	httpjson.Write(w, http.StatusOK, msgs)
}

// SendAgentMessage sends a user message to the agent.
// The agent exec runs in a background goroutine; returns 202 immediately.
// Returns 409 if an exec is already in flight. The `?thread=<id>` query
// parameter (or body field) selects which thread receives the message;
// when omitted, the active thread is used.
func (h *Handler) SendAgentMessage(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	if h.agentSession == nil {
		http.Error(w, "agent session not configured", http.StatusServiceUnavailable)
		return
	}
	req, ok := httpjson.DecodeBody[struct {
		Message     string `json:"message"`
		FocusedSpec string `json:"focused_spec"`
		FocusedTask string `json:"focused_task"`
		Thread      string `json:"thread"`
		Harness     string `json:"harness"`
	}](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}
	// Which harness runs this turn. Empty or unknown falls back to the default;
	// the frontend only offers installed harnesses.
	sb := harness.DefaultFrom(req.Harness)

	// Exactly one of focused_spec / focused_task may be set.
	if req.FocusedSpec != "" && req.FocusedTask != "" {
		http.Error(w, "focused_spec and focused_task are mutually exclusive", http.StatusUnprocessableEntity)
		return
	}

	// Resolve and validate focused_task UUID.
	var focusedTaskID string
	if ft := strings.TrimSpace(req.FocusedTask); ft != "" {
		taskUUID, parseErr := uuid.Parse(ft)
		if parseErr != nil {
			http.Error(w, "focused_task: invalid UUID", http.StatusBadRequest)
			return
		}
		if s, ok := h.currentStore(); ok {
			if _, lookupErr := s.GetTask(r.Context(), taskUUID); lookupErr != nil {
				http.Error(w, "focused_task: task not found", http.StatusNotFound)
				return
			}
		}
		focusedTaskID = taskUUID.String()
	}

	threadID := strings.TrimSpace(req.Thread)
	if threadID == "" {
		threadID = h.threadIDFromRequest(r)
	}
	threads := h.threadsManager()
	cs := h.lookupThreadStore(threadID)
	if cs == nil {
		http.Error(w, "thread not found", http.StatusNotFound)
		return
	}

	// What follows reads and changes the thread, so it needs the turn first.
	turn, ok := h.agentSession.Begin(threadID)
	if !ok {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error": "agent is busy",
		})
		return
	}
	accepted := false
	defer func() {
		if !accepted {
			turn.End()
		}
	}()

	// Check thread mode pin — reject if the incoming message is for the wrong mode.
	existingSess, _ := cs.LoadSession()
	if existingSess.FocusedTask != "" && req.FocusedSpec != "" {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error": "thread is pinned to task-mode; focused_spec not allowed",
		})
		return
	}
	if existingSess.FocusedSpec != "" && focusedTaskID != "" {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"error": "thread is pinned to spec-mode; focused_task not allowed",
		})
		return
	}

	pinnedTaskID := existingSess.FocusedTask
	if pinnedTaskID == "" {
		pinnedTaskID = focusedTaskID
	}
	taskStore, _ := h.currentStore()
	if pinnedTaskID != "" {
		if taskStore == nil {
			fail(w, r, failNoWorkspace, nil)
			return
		}
		if reason := refusedPromptChange(r.Context(), taskStore, pinnedTaskID); reason != "" {
			httpjson.Write(w, http.StatusConflict, map[string]any{"error": reason})
			return
		}
	}

	// Append user message to conversation store.
	userMsg := agentsession.Message{
		Role:        "user",
		Content:     req.Message,
		Timestamp:   time.Now().UTC(),
		FocusedSpec: req.FocusedSpec,
		FocusedTask: focusedTaskID,
	}
	if err := cs.AppendMessage(userMsg); err != nil {
		http.Error(w, "failed to persist message", http.StatusInternalServerError)
		return
	}
	threads.Touch(threadID)

	// Pin thread mode before exec so the mode is durable even if exec crashes.
	if existingSess.FocusedTask == "" && existingSess.FocusedSpec == "" {
		if focusedTaskID != "" {
			_ = cs.SaveSession(agentsession.ResumeInfo{
				SessionID:   existingSess.SessionID,
				FocusedTask: focusedTaskID,
			})
		} else if req.FocusedSpec != "" {
			_ = cs.SaveSession(agentsession.ResumeInfo{
				SessionID:   existingSess.SessionID,
				FocusedSpec: req.FocusedSpec,
			})
		}
	}

	// Expand slash commands before building exec args.
	prompt := req.Message
	if h.commandRegistry != nil {
		if expanded, ok := h.commandRegistry.Expand(req.Message, req.FocusedSpec); ok {
			prompt = expanded
		}
	}
	specsBefore := snapshotSpecs(r.Context(), h.currentWorkspaces())

	// Slash commands can expand to a leading `/spec-new <path>` line
	// (see create-command-expansion). When they do, scaffold the file
	// server-side immediately so the agent sees an already-created spec
	// instead of having to echo the directive. Errors here are user-
	// fixable (empty title, collision-loop exhausted, invalid path),
	// so surface a 400 rather than spinning the agent.
	if strings.HasPrefix(strings.TrimSpace(prompt), "/spec-new") {
		next, createdPath, serr := applySlashSpecNew(prompt, firstWorkspace(h.currentWorkspaces()), time.Now().UTC())
		if serr != nil && createdPath == "" {
			http.Error(w, "slash command: "+serr.Error(), http.StatusBadRequest)
			return
		}
		if serr != nil {
			if err := cs.AppendMessage(agentsession.Message{
				Role:        "system",
				Content:     directiveProblem(createdPath, serr),
				Timestamp:   time.Now().UTC(),
				FocusedSpec: createdPath,
			}); err != nil {
				slog.Warn("agent turn: store a message", "thread", threadID, "err", err)
			}
		}
		prompt = next
		if createdPath != "" {
			// Thread the just-scaffolded spec through to the agent: the
			// directive line has been stripped, so without this hint the
			// agent would not know what path to populate.
			prompt = "[Focused spec: " + createdPath + "]\n\n" + prompt
			if req.FocusedSpec == "" {
				req.FocusedSpec = createdPath
			}
		}
	}
	// A command names the focused spec in its own words.
	if req.FocusedSpec != "" && !strings.HasPrefix(strings.TrimSpace(req.Message), "/") {
		prompt = "[Focused spec: " + req.FocusedSpec + "]\n\n" + prompt
	}

	if pinnedTaskID != "" {
		// Task-mode: inject the task-prompt refinement system prompt instead of
		// the spec system prompt.
		if prefix := h.buildTaskModeSystemPrompt(r.Context(), pinnedTaskID); prefix != "" {
			prompt = prefix + "\n\n" + prompt
		}
	} else {
		prompt = assembleAgentPrompt(h.currentWorkspaces(), req.FocusedSpec, prompt)
	}

	// Auto-start the agent session if not already running.
	if !h.agentSession.IsRunning() {
		if err := h.agentSession.Start(r.Context()); err != nil {
			http.Error(w, "failed to start agent session: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	accepted = true
	// The turn outlives the request, whose context ends with the response.
	turnCtx := context.WithoutCancel(r.Context())
	h.goBackground("agent-turn", func() {
		h.runAgentTurn(turnCtx, agentTurn{
			Turn:         turn,
			conversation: cs,
			threadID:     threadID,
			message:      req.Message,
			prompt:       prompt,
			harness:      sb,
			focusedSpec:  req.FocusedSpec,
			focusedTask:  focusedTaskID,
			pinnedTask:   pinnedTaskID,
			specsBefore:  specsBefore,
			store:        taskStore,
			threads:      threads,
			workspaces:   h.currentWorkspaces(),
			usageKey:     h.activeDataKey(),
		})
	})

	httpjson.Write(w, http.StatusAccepted, map[string]any{"status": "accepted"})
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

// StreamAgentMessages streams the current agent exec's raw stdout.
// Uses the same plain-text streaming pattern as task log streaming
// (streamLiveLog) so the frontend can reuse renderPrettyLogs().
// Returns 204 No Content if no exec is in flight, or if the `?thread=<id>`
// query parameter does not match the thread that owns the exec.
func (h *Handler) StreamAgentMessages(w http.ResponseWriter, r *http.Request) {
	// Hidden workspace: nothing to stream, matching /api/config.
	if h.agentSession == nil || h.workspaceHiddenFromRequest(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Resolve the requested thread. An explicit ?thread= must match the
	// in-flight thread exactly; otherwise the client is either polling
	// for its own thread (which isn't the one running) or looking at a
	// different workspace group.
	threadID := strings.TrimSpace(r.URL.Query().Get("thread"))

	// Poll briefly for the live log — there's a race between the client
	// connecting here and the exec goroutine creating the live log.
	var lr *livelog.Reader
	for range 20 { // up to ~2s
		lr = h.agentSession.LogReader(threadID)
		if lr != nil {
			break
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	if lr == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	relayLiveChunks(w, flusher, r, lr)
}

// ClearAgentMessages clears a thread's conversation history and
// session. The `?thread=<id>` query parameter selects which thread;
// when omitted the active thread is used.
func (h *Handler) ClearAgentMessages(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	cs := h.lookupThreadStore(h.threadIDFromRequest(r))
	if cs == nil {
		httpjson.Write(w, http.StatusOK, map[string]any{"status": "cleared"})
		return
	}
	if err := cs.Clear(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"status": "cleared"})
}

// InterruptAgentMessage interrupts the current agent turn. When a
// `?thread=<id>` is supplied it must match the in-flight thread,
// otherwise the request is rejected (409). Returns 409 if no exec is
// in flight.
func (h *Handler) InterruptAgentMessage(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	if h.agentSession == nil {
		http.Error(w, "agent session not configured", http.StatusServiceUnavailable)
		return
	}
	if threadID := strings.TrimSpace(r.URL.Query().Get("thread")); threadID != "" {
		owner := h.agentSession.BusyThreadID()
		if owner != "" && owner != threadID {
			httpjson.Write(w, http.StatusConflict, map[string]any{
				"error": "a different thread is currently running",
			})
			return
		}
	}
	if err := h.agentSession.Interrupt(); err != nil {
		httpjson.Write(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"status": "interrupted"})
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
	if groupKey == "" || h.configDir == "" {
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
	existing, _ := store.ReadAgentSessionUsage(h.configDir, groupKey, time.Time{})
	rec := store.TurnUsageRecord{
		Turn:                 len(existing) + 1,
		Timestamp:            time.Now().UTC(),
		InputTokens:          usage.InputTokens,
		OutputTokens:         usage.OutputTokens,
		CacheReadInputTokens: usage.CacheReadInputTokens,
		CacheCreationTokens:  usage.CacheCreationInputTokens,
		CostUSD:              usage.CostUSD,
		StopReason:           usage.StopReason,
		Sandbox:              sb,
		SubAgent:             store.SandboxActivityAgentSession,
	}
	if err := store.AppendAgentSessionUsage(h.configDir, groupKey, rec); err != nil {
		slog.Warn("agentsession: failed to append round usage", "error", err)
	}
}

// GetAgentCommands returns the list of available slash commands.
func (h *Handler) GetAgentCommands(w http.ResponseWriter, _ *http.Request) {
	if h.commandRegistry == nil {
		httpjson.Write(w, http.StatusOK, []any{})
		return
	}
	httpjson.Write(w, http.StatusOK, h.commandRegistry.Commands())
}
