// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/agentgraph"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// agenticModelConfig derives how an in-process run reaches a model from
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
func (r *Runner) agenticModelConfig(model string) (agentgraph.ModelConfig, error) {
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
		Model:    model,
		BaseURL:  baseURL,
		APIKey:   cfg.APIKey,
	}, nil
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
		_ = json.Unmarshal(ev.Payload, &p, jsonopt.Read)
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
		_ = json.Unmarshal(ev.Payload, &p, jsonopt.Read)
		if p.ToolCall.Name == "" {
			return "", nil, false
		}
		return trace("tool", label+" used "+p.ToolCall.Name, p.ToolCall.Name)
	default:
		return "", nil, false
	}
}

// runInProcess is runOn for the harness that is a part of this program. It has one agent do the
// work, or those of a fleet, which hand it to each other.
func (r *Runner) runInProcess(ctx context.Context, on harness.Pick, run agentRun) (*agentResult, error) {
	model, err := r.agenticModelConfig(on.Model)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", run.role, err)
	}
	var printed, events bytes.Buffer
	agent := harness.Listen(on.Harness, tee(&events, run.events))
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	heard := hear(r.silence, end)
	defer heard.stop()
	run.shift.begin()
	output := tee(&printed, run.live, listen(agent, run.shift), heard)
	work := agentgraph.Work{
		ID: run.name, Model: model, Prompt: run.prompt + tellVariables(run.env), Dir: run.dir,
		Told: func(e agentgraph.Event) {
			if line, err := json.Marshal(e, jsonopt.Write); err == nil { // it was read from JSON
				_, _ = output.Write(append(line, '\n')) // buffers and live logs take everything
			}
			if run.told != nil {
				run.told(e)
			}
		},
	}
	if run.anywhere || run.need.Toolless {
		work.Dir = ""
	}
	var graph agentgraph.Result
	if run.fleet != nil {
		graph, err = agentgraph.RunFleet(ctx, work, *run.fleet, r.agents.get())
	} else {
		graph, err = agentgraph.RunAgent(ctx, work, run.role, "")
	}

	out := &agentOutput{Output: agent.Output, On: on.Harness}
	res := &agentResult{RawStdout: printed.Bytes(), Events: events.Bytes(), Graph: &graph.Trace}
	if out.Read {
		res.Output = out
	}
	switch {
	case ctx.Err() != nil:
		return res, fmt.Errorf("%s: the agent was stopped: %w", run.role, context.Cause(ctx))
	case err != nil:
		return res, &agentError{role: run.role, text: err.Error(), reason: reasonOf(out, err.Error())}
	}
	return res, nil
}

// tellVariables returns what a prompt has to say about the environment, which an agent in this
// process does not have.
func tellVariables(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nThese variables are not set in your shell. Write their values in place of them:\n")
	for _, name := range slices.Sorted(maps.Keys(env)) {
		fmt.Fprintf(&b, "%s=%s\n", name, env[name])
	}
	return b.String()
}

// watchFleet returns what puts the events of a fleet on the task's timeline, where its graph is
// drawn from, and what waits for the last one.
func (x *taskRun) watchFleet() (told func(agentgraph.Event), done func()) {
	// The agents must not wait for the store, so events that come faster than
	// it takes them are dropped here. The output of the run has them all.
	events := make(chan agentgraph.Event, 256)
	var written sync.WaitGroup
	written.Go(func() {
		for ev := range events {
			if kind, data, ok := agenticEvent(ev); ok {
				x.event(kind, data)
			}
		}
	})
	told = func(ev agentgraph.Event) {
		select {
		case events <- ev:
		default:
		}
	}
	return told, func() {
		close(events)
		written.Wait()
	}
}

// keepGraph stores which agents of a fleet took part.
func (x *taskRun) keepGraph(graph *agentgraph.Trace) {
	trace, err := json.Marshal(graph, jsonopt.Write)
	if err == nil {
		err = x.store.UpdateTaskTrace(x.ctx, x.id, string(trace))
	}
	x.check("the trace", err)
}
