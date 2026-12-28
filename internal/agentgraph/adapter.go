// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph

import (
	"cmp"
	"context"
	"fmt"

	"latere.ai/x/topos"
)

// Work is what is given to an agent.
type Work struct {
	ID     string // of the run
	Agent  string // its name in the events
	Model  ModelConfig
	Prompt string
	Dir    string // where the tools of the agent work
	// Told gets what the agent does while it does it, one call at a time, and at the end a
	// Result. It must not block. May be nil.
	Told func(Event)
}

// Run has one agent do the work and returns its answer. Without a folder it has no tool and
// can only answer the prompt. A model without a credential is refused with
// ErrNoModelCredential before anything runs.
func Run(ctx context.Context, w Work) (answer string, err error) {
	model, err := modelOptions(w.Model)
	if err != nil {
		return "", err
	}
	region := topos.Region{Entry: topos.AgentSpec{Name: cmp.Or(w.Agent, "agent")}, Autonomy: topos.Pinned}
	if w.Dir == "" {
		region.Entry.Tools = []string{} // nil would grant every tool, a shell among them
	}
	watch := &watch{told: w.Told}
	runner, err := topos.NewRunner(topos.Options{SessionID: w.ID, Model: model, Workdir: w.Dir, Observer: watch.see})
	if err != nil {
		return "", fmt.Errorf("start the agent: %w", err)
	}
	if err := watch.begin(w.Model.Model); err != nil {
		return "", err
	}
	res, err := runner.Run(ctx, region, w.Prompt)
	if err != nil {
		return "", err
	}
	return res.Final, watch.end(res.Final)
}
