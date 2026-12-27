// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// withoutTools returns an agent that answers prompts, and books what it uses as work of a
// kind in the workspace. A prompt has all that the agent knows, so text of others can be in
// it. second is for an opinion on what the usual one has said.
func (b *Board) withoutTools(activity store.SandboxActivity, second bool) ask.Agent {
	return func(ctx context.Context, prompt string) (string, error) {
		folders := b.Folders()
		answer, err := b.runner.Answer(ctx, runner.AnswerTurn{Folders: folders, Activity: activity, Prompt: prompt, Second: second})
		if errors.Is(err, runner.ErrLimit) {
			return "", &ask.Error{Problem: ask.AtLimit, Err: err}
		}
		if _, missing := errors.AsType[*harness.NotInstalledError](err); missing {
			return "", &ask.Error{Problem: ask.NoAgent, Err: err}
		}
		if err != nil {
			return "", err
		}
		b.bookRound(ctx, b.key, folders, answer.Usage)
		return answer.Text, nil
	}
}
