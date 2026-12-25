// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package agentgraph embeds the topos runtime SDK (latere.ai/x/topos) as
// wallfacer's in-process agent-graph execution path. It is the single seam
// through which wallfacer uses topos: no other wallfacer package imports the
// runtime, and nothing imports its engine subpackages, so the dependency stays
// the curated embeddable surface. A boundary test enforces that.
//
// [RunFlowWithModel] runs the agents of a flow and [RunAgent] a single one, both
// in a folder of the host. graph.go turns a flow into the graph that topos runs,
// model.go chooses the model, and adapter.go turns the result into what a task
// keeps.
package agentgraph

import (
	"context"
	"errors"

	"latere.ai/x/topos"
)

// errNoModelSelected reports topos options that name no model. The runtime
// resolves such options to its test model, so the seam refuses them: the test
// model is reachable only by naming it.
var errNoModelSelected = errors.New("agentgraph: options select no model")

// Runner is wallfacer's wrapper over a topos.Runner.
type Runner struct {
	inner *topos.Runner
}

// NewRunner builds an agent-graph runner from topos options. Options that
// select no model (no kind and no client) return an error.
func NewRunner(opts topos.Options) (*Runner, error) {
	if opts.Model.Kind == "" && opts.Model.Client == nil {
		return nil, errNoModelSelected
	}
	r, err := topos.NewRunner(opts)
	if err != nil {
		return nil, err
	}
	return &Runner{inner: r}, nil
}

// Run executes a region and returns its result (final text + trace graph).
func (a *Runner) Run(ctx context.Context, region topos.Region, task string) (topos.RunResult, error) {
	return a.inner.Run(ctx, region, task)
}
