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

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/inprocess"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// inProcessModel derives how an in-process run reaches a model from
// wallfacer's global credential settings (the .env file), the same source the
// subprocess harnesses read. A configured ANTHROPIC_BASE_URL routes through Lux
// (the gateway); a bare key talks to the provider directly. Only the static
// x-api-key credential is wired for now; Bearer-style tokens
// (ANTHROPIC_AUTH_TOKEN, CLAUDE_CODE_OAUTH_TOKEN) are deferred (they need a
// per-call BearerSource).
//
// Without an ANTHROPIC_API_KEY (no env file, an unreadable one, or one that
// does not set the key) it returns inprocess.ErrNoModelCredential, and a
// secret-store failure returns envconfig.ErrSecretStore: either way the caller
// has no config to run with.
func (r *Runner) inProcessModel(model string) (inprocess.ModelConfig, error) {
	var cfg envconfig.Config
	if r.envFile != "" {
		parsed, err := envconfig.Parse(r.envFile)
		if errors.Is(err, envconfig.ErrSecretStore) {
			return inprocess.ModelConfig{}, err
		}
		// Parse returns an empty Config on ordinary file errors, which reads
		// as no credential below.
		cfg = parsed
	}
	if cfg.APIKey == "" {
		return inprocess.ModelConfig{}, inprocess.ErrNoModelCredential
	}
	mode := inprocess.ModelModeDirect
	baseURL := ""
	if cfg.BaseURL != "" {
		mode = inprocess.ModelModeLux
		baseURL = gatewayRoot(cfg.BaseURL)
	}
	return inprocess.ModelConfig{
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

// runInProcess is runOn for the harness that is a part of this program.
func (r *Runner) runInProcess(ctx context.Context, on harness.Pick, run agentRun) (*agentResult, error) {
	model, err := r.inProcessModel(on.Model)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", run.role, err)
	}
	var printed, events bytes.Buffer
	agent := harness.Follow(on.Harness, tee(&events, run.events))
	ctx, end := context.WithCancelCause(ctx)
	defer end(nil)
	heard := hear(r.silence, end)
	defer heard.stop()
	r.inProcess.Add(1)
	defer r.inProcess.Add(-1)
	run.shift.begin()
	output := tee(&printed, run.live, listen(agent, run.shift), heard)
	work := inprocess.Work{
		ID: run.name, Agent: run.role, Model: model, Prompt: run.prompt + tellVariables(run.env), Dir: run.dir,
		Told: func(e inprocess.Event) {
			if line, err := json.Marshal(e, jsonopt.Write); err == nil { // it was read from JSON
				_, _ = output.Write(append(line, '\n')) // buffers and live logs take everything
			}
		},
	}
	if run.anywhere || run.need.Toolless {
		work.Dir = ""
	}
	_, err = inprocess.Run(ctx, work) // the answer is in the output as well

	out := &agentOutput{Output: agent.Output, On: on.Harness}
	res := &agentResult{RawStdout: printed.Bytes(), Events: events.Bytes()}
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
