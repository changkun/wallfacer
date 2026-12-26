// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
)

// CriticRoundResult is the output of one review critic round: the markdown text
// plus the token usage and cost the agent reported, so callers can report it
// back to review (which records it in the session's end.json) and attribute the
// spend to the task.
type CriticRoundResult struct {
	Text              string
	InputTokens       int
	OutputTokens      int
	CacheReadTokens   int
	CacheCreateTokens int
	CostUSD           float64
}

// RunCriticRound asks an agent on harness sb for one round of a review, with
// cwd as its folder so that it can read the code around the change. It stays on
// that harness, because a review counts who said what. A deadline of 0 is none.
func (r *Runner) RunCriticRound(ctx context.Context, prompt string, sb harness.ID, cwd string, deadline time.Duration) (CriticRoundResult, error) {
	if deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, deadline)
		defer cancel()
	}
	out, err := r.ask(ctx, harness.Choice{Harness: sb}, agentRun{
		role:   "review-critic",
		prompt: prompt,
		dir:    cwd,
		labels: map[string]string{"wallfacer.task.activity": "review_critic"},
		need:   harness.Need{Turns: true}, alone: true,
	})
	if err != nil {
		return CriticRoundResult{}, err
	}
	return CriticRoundResult{
		Text:              out.Result,
		InputTokens:       out.Usage.InputTokens,
		OutputTokens:      out.Usage.OutputTokens,
		CacheReadTokens:   out.Usage.CacheReadInputTokens,
		CacheCreateTokens: out.Usage.CacheCreationInputTokens,
		CostUSD:           out.TotalCostUSD,
	}, nil
}
