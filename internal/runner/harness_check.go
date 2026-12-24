// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agentgraph"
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
	probe := &Runner{backend: r.backend, envFile: envFile, allowTestModel: r.allowTestModel}
	name := "wallfacer-check-" + uuid.NewString()[:8]
	if harness.InProcess(sb) {
		cfg, err := probe.agenticModelConfig()
		if err != nil {
			return HarnessCheck{}, err
		}
		res, err := agentgraph.RunAgent(ctx, name, cfg, "check", "", prompt, "", nil)
		if err != nil {
			return HarnessCheck{}, err
		}
		return checked(res.Final), nil
	}
	out, err := probe.runOneShotContainer(ctx, name, prompt, sb, "", map[string]string{"wallfacer.task.activity": "check"})
	if err != nil {
		return HarnessCheck{}, err
	}
	if out.IsError {
		if text := strings.TrimSpace(out.Result); text != "" {
			return HarnessCheck{}, errors.New(text)
		}
		return HarnessCheck{}, errors.New("the agent reported an error without a text")
	}
	return checked(out.Result), nil
}

func checked(answer string) HarnessCheck {
	return HarnessCheck{Answer: answer, Verdict: parseTestVerdict(answer, nil, nil)}
}
