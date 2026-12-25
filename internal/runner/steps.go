// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"

	"latere.ai/x/wallfacer/internal/flow"
)

// RunStep runs the agent of one step of the task's flow.
func (x *taskRun) RunStep(ctx context.Context, step flow.Step, prompt string) (string, error) {
	role, ok := x.r.agents.get().Get(step.AgentSlug)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", step.AgentSlug)
	}
	res, err := x.r.runAgent(ctx, role, x.task, prompt, runAgentOpts{})
	if err != nil {
		return "", err
	}
	return res.Output.Result, nil
}

// StageDone lets the next steps begin.
func (x *taskRun) StageDone() error { return nil }
