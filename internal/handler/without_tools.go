// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// jobAt returns work for an agent at something of the workspace. The workspace has the costs,
// and so has the organization with rules for its folders.
func (b *Board) jobAt(piece atwork.Piece) runner.Job {
	piece.Workspace = b.id
	folders := b.Folders()
	return runner.Job{At: piece, Folders: folders, Book: func(used store.TurnUsageRecord) {
		b.spend(b.open, used.Usage(), folders...)
		b.bookUse(used)
	}}
}

// bookUse puts what an agent has used without a task on the account of the workspace. A server
// without a folder for its settings keeps none.
func (b *Board) bookUse(used store.TurnUsageRecord) {
	if b.key == "" || b.configDir == "" {
		return
	}
	if err := store.AppendAgentSessionUsage(b.configDir, b.key, used); err != nil {
		logger.Handler.Warn("what an agent has used is not in the costs of the workspace", "workspace", b.id, "activity", used.SubAgent, "error", err)
	}
}

// withoutTools returns an agent that answers prompts for a piece of work. A prompt has all that
// the agent knows, so text of others can be in it. second is for an opinion on what the usual one
// has said.
func (b *Board) withoutTools(piece atwork.Piece, activity store.SandboxActivity, second bool) ask.Agent {
	return func(ctx context.Context, prompt string) (string, error) {
		answer, err := b.runner.Answer(ctx, runner.AnswerTurn{Job: b.jobAt(piece), Activity: activity, Prompt: prompt, Second: second})
		if errors.Is(err, runner.ErrLimit) {
			return "", &ask.Error{Problem: ask.AtLimit, Err: err}
		}
		if _, missing := errors.AsType[*harness.NotInstalledError](err); missing {
			return "", &ask.Error{Problem: ask.NoAgent, Err: err}
		}
		return answer, err
	}
}
