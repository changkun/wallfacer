// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"os"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// An Answer is what an agent said that had no tools.
type Answer struct {
	Text  string
	Usage store.TurnUsageRecord // of the activity that it was for
}

// longestAnswer is how long an agent may take for one.
const longestAnswer = 10 * time.Minute

// Answer has an agent answer a prompt about work in some folders. It runs in an empty one. It has no tools, or, on a
// harness that cannot do that, only those that read (see harness.Harness.Toolless). So no
// other harness takes over when one is at its limit: that is [ErrLimit]. A harness that is
// not on this computer is an [*harness.NotInstalledError].
func (r *Runner) Answer(ctx context.Context, folders []string, activity store.SandboxActivity, prompt string) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, longestAnswer)
	defer cancel()
	empty, err := os.MkdirTemp(r.tmpDir, "wallfacer-answer-*")
	if err != nil {
		return Answer{}, fmt.Errorf("make an empty folder for the agent: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(empty); err != nil {
			logger.Runner.Warn("the empty folder of an agent stays", "folder", empty, "error", err)
		}
	}()
	out, err := r.ask(ctx, r.settings().ChoiceFor(activity), agentRun{
		role: string(activity), prompt: prompt, dir: empty, anywhere: true, folders: folders, need: harness.Need{Toolless: true}, alone: true,
		labels: map[string]string{"wallfacer.task.activity": string(activity)},
	})
	if err != nil {
		return Answer{}, err
	}
	return Answer{Text: out.Answer, Usage: out.record(activity)}, nil
}
