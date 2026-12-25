// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/agentgraph"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// agenticModelConfig derives the model selection for an in-process run from
// wallfacer's global credential settings (the .env file), the same source the
// subprocess harnesses read. A configured ANTHROPIC_BASE_URL routes through Lux
// (the gateway); a bare key talks to the provider directly. Only the static
// x-api-key credential is wired for now; Bearer-style tokens
// (ANTHROPIC_AUTH_TOKEN, CLAUDE_CODE_OAUTH_TOKEN) are deferred (they need a
// per-call BearerSource).
//
// Without an ANTHROPIC_API_KEY (no env file, an unreadable one, or one that
// does not set the key) it returns agentgraph.ErrNoModelCredential, and a
// secret-store failure returns envconfig.ErrSecretStore: either way the caller
// has no config to run with.
func (r *Runner) agenticModelConfig() (agentgraph.ModelConfig, error) {
	var cfg envconfig.Config
	if r.envFile != "" {
		parsed, err := envconfig.Parse(r.envFile)
		if errors.Is(err, envconfig.ErrSecretStore) {
			return agentgraph.ModelConfig{}, err
		}
		// Parse returns an empty Config on ordinary file errors, which reads
		// as no credential below.
		cfg = parsed
	}
	if cfg.APIKey == "" {
		return agentgraph.ModelConfig{}, agentgraph.ErrNoModelCredential
	}
	mode := agentgraph.ModelModeDirect
	baseURL := ""
	if cfg.BaseURL != "" {
		mode = agentgraph.ModelModeLux
		baseURL = gatewayRoot(cfg.BaseURL)
	}
	return agentgraph.ModelConfig{
		Mode:     mode,
		Provider: "anthropic",
		Model:    cfg.DefaultModel,
		BaseURL:  baseURL,
		APIKey:   cfg.APIKey,
	}, nil
}

// inProcessFailure is a run in this process that did not start or did not
// finish. A missing credential has a category and one fixed sentence of its own.
func inProcessFailure(err error) failure {
	if errors.Is(err, agentgraph.ErrNoModelCredential) {
		return failure{err: err, category: store.FailureCategoryModelCredential, text: harness.ToposCredentialRequired, detail: err.Error()}
	}
	return failure{err: err}
}

// gatewayRoot reduces the .env's ANTHROPIC_BASE_URL, which is shaped for the
// CLIs (Claude Code dials the gateway's anthropic-wire door, e.g.
// https://api.latere.ai/v1/models/anthropic), to the gateway root the
// lux-native dialect (POST /lux/v1/generate) lives under, e.g.
// https://api.latere.ai/v1/models. Only the trailing /anthropic door segment
// is dropped: a gateway served under a base path keeps that path, and one at
// the root of its host reduces to the origin. Query and fragment are dropped.
// The .env stays harness-shaped; the model leg derives the base it needs. An
// unparseable value passes through untouched so the resulting request error
// names the configured URL.
func gatewayRoot(harnessBase string) string {
	u, err := url.Parse(harnessBase)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return harnessBase
	}
	path := strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/anthropic")
	return u.Scheme + "://" + u.Host + path
}

// agenticEvent maps a topos trace event to a task-timeline event, returning
// ok=false for events that should not surface (lifecycle bookkeeping, empty
// payloads). It renders the agent-graph run as a readable live trace: each agent
// turn's assistant text, delegations, and tool use. The agent label is the
// trace node id (ev.Node) so the timeline lines join to graph nodes.
func agenticEvent(ev agentgraph.Event) (store.EventType, map[string]string, bool) {
	label := ev.AgentID
	if label == "" {
		label = ev.Node
	}
	// trace builds the timeline data: a human "result" line (so the events tab
	// reads naturally) plus structured fields the Agent Graph view groups on
	// (source marks it as an agent-graph trace; node is the trace join key).
	trace := func(kind, result, text string) (store.EventType, map[string]string, bool) {
		return store.EventTypeSystem, map[string]string{
			"result": result,
			"source": "agentgraph",
			"kind":   kind,
			"node":   ev.Node,
			"agent":  label,
			"text":   text,
		}, true
	}
	switch ev.Name {
	case "AssistantMessage":
		var p struct {
			Text string `json:"text"`
		}
		_ = json.Unmarshal(ev.PayloadJSON, &p, jsonopt.Read)
		if p.Text == "" {
			return "", nil, false
		}
		return trace("assistant", label+": "+p.Text, p.Text)
	case "SubagentStart":
		return trace("delegate", "↳ delegated to "+label, "")
	case "PostToolUse":
		var p struct {
			ToolCall struct {
				Name string `json:"name"`
			} `json:"tool_call"`
		}
		_ = json.Unmarshal(ev.PayloadJSON, &p, jsonopt.Read)
		if p.ToolCall.Name == "" {
			return "", nil, false
		}
		return trace("tool", label+" used "+p.ToolCall.Name, p.ToolCall.Name)
	default:
		return "", nil, false
	}
}

// runInProcess does the task with agents that run in this process: those of an
// agentic flow, or a single one. They work in the task's worktree. What they do
// is on the task's timeline as it happens, and what they changed is committed
// and merged at the end, without a stop for review and without a test.
func (x *taskRun) runInProcess(ctx context.Context) {
	// Without a model nothing is set up on behalf of the task.
	cfg, err := x.r.agenticModelConfig()
	if err != nil {
		x.r.failTask(x.taskRecord, inProcessFailure(err))
		return
	}
	if err := x.prepareWorktrees(); err != nil {
		x.r.failTask(x.taskRecord, failure{err: err, category: store.FailureCategoryWorktree, session: x.session})
		return
	}
	res, runErr := x.runGraph(ctx, cfg)
	if err := x.keepCommits(x.turns + 1); err != nil {
		x.r.failTask(x.taskRecord, commitHistoryFailure(err))
		return
	}
	if x.wasStopped(runErr) {
		x.stop(nil)
		return
	}
	if runErr != nil {
		x.r.failTask(x.taskRecord, inProcessFailure(runErr))
		return
	}

	x.keepGraph(res)
	x.messagesRead()
	x.end(x.store.EndTurn(x.ctx, x.id))
	if x.goesOn || x.move(store.TaskStatusCommitting, store.TriggerSystem) != nil {
		return
	}
	x.event(store.EventTypeSpanEnd, store.WaitingSpan)
	// A task without a workspace has no worktree, and nothing to commit.
	if len(x.worktrees) > 0 {
		if err := x.r.Commit(x.id, ""); err != nil {
			x.r.failTask(x.taskRecord, failure{err: err, category: store.FailureCategoryCommit, keep: true})
			return
		}
	}
	_ = x.move(store.TaskStatusDone, store.TriggerSystem) // logged
}

// keepGraph stores the answer and which agents took part in it.
func (x *taskRun) keepGraph(res agentgraph.Result) {
	x.setResult(res.Final, "", "end_turn", 0)
	trace, err := json.Marshal(res.Trace, jsonopt.Write)
	if err == nil {
		err = x.store.UpdateTaskTrace(x.ctx, x.id, string(trace))
	}
	x.check("the trace", err)
	x.event(store.EventTypeOutput, map[string]string{"result": res.Final})
}

// runGraph runs the agents and puts their events on the task's timeline.
// StopAgents ends it.
func (x *taskRun) runGraph(ctx context.Context, cfg agentgraph.ModelConfig) (agentgraph.Result, error) {
	// The agents must not wait for the store, so events that come faster than
	// it takes them are dropped.
	events := make(chan agentgraph.Event, 256)
	written := make(chan struct{})
	go func() {
		defer close(written)
		for ev := range events {
			if kind, data, ok := agenticEvent(ev); ok {
				x.event(kind, data)
			}
		}
	}()
	defer func() {
		close(events)
		<-written
	}()
	onEvent := func(ev agentgraph.Event) {
		select {
		case events <- ev:
		default:
		}
	}
	// What the agents do is on the timeline, not in the live log.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	agent := &workingAgent{stop: cancel, silent: true}
	_, leave := x.r.working.join(x.id, agent)
	defer leave()
	if x.r.isCancelled(x.id) {
		return agentgraph.Result{}, errStopped
	}
	dir := x.r.homeOf(x.id).workDir(x.worktrees)
	var res agentgraph.Result
	var err error
	if x.flow.Agentic {
		res, err = agentgraph.RunFlowWithModel(ctx, x.id.String(), cfg, x.flow, x.r.agents.get(), x.fresh, dir, onEvent)
	} else {
		res, err = agentgraph.RunAgent(ctx, x.id.String(), cfg, "implement", "", x.fresh, dir, onEvent)
	}
	if err != nil && agent.wasStopped() {
		err = fmt.Errorf("%w: %w", errStopped, err)
	}
	return res, err
}
