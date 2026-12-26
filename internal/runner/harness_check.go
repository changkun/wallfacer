// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/harness"
)

// HarnessCheck is what an agent said when it was asked whether it works.
type HarnessCheck struct {
	Answer  string
	Verdict string // "pass", "fail", or empty when the answer has neither
}

// CheckHarness asks the agent of a harness one question. It starts the same
// program that a task would, with the credentials and models of envFile, and
// belongs to no task. An error means that the agent gave no answer.
func (r *Runner) CheckHarness(ctx context.Context, sb harness.ID, envFile, prompt string) (HarnessCheck, error) {
	// Not r with another file set: tasks are reading the settings of r meanwhile.
	probe := &Runner{backend: r.backend, binaries: r.binaries, envFile: envFile}
	out, err := probe.ask(ctx, harness.Choice{Harness: sb}, agentRun{
		role: "check", prompt: prompt, labels: map[string]string{"wallfacer.task.activity": "check"},
		alone: true,
	})
	if err != nil {
		if e, ok := errors.AsType[*agentError](err); ok {
			return HarnessCheck{}, errors.New(failureText(e))
		}
		return HarnessCheck{}, err
	}
	return HarnessCheck{Answer: out.Result, Verdict: parseTestVerdict(out.Result, nil, nil)}, nil
}
