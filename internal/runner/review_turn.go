// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
)

// ReviewTurn is one answer that a review asks of an agent.
type ReviewTurn struct {
	On     harness.ID // it stays on this one, because a review counts who said what
	Model  string     // of that harness; the one of the settings when it is empty
	Prompt string
	Dir    string // where it reads the code around the change
	// Folders are those whose work is reviewed.
	Folders []string
	// Session is the one that did the work. The agent answers in a copy of it. Only for a
	// harness that can fork. With another Model than that of the session, all of it is read anew.
	Session string
	// Reads keeps the agent from changing files.
	Reads    bool
	Deadline time.Duration // 0 is none
}

// ReviewAnswer is what the agent said and what that has used, for the records of the
// review and the accounts of the task.
type ReviewAnswer struct {
	Text              string
	InputTokens       int
	OutputTokens      int
	CacheReadTokens   int
	CacheCreateTokens int
	CostUSD           float64
}

// Review asks an agent for one turn of a review.
func (r *Runner) Review(ctx context.Context, turn ReviewTurn) (ReviewAnswer, error) {
	if turn.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, turn.Deadline)
		defer cancel()
	}
	out, err := r.ask(ctx, harness.Choice{Harness: turn.On, Model: turn.Model}, agentRun{
		role:    "review",
		prompt:  turn.Prompt,
		session: turn.Session, fork: turn.Session != "",
		reads: turn.Reads,
		dir:   turn.Dir, folders: turn.Folders,
		labels: map[string]string{"wallfacer.task.activity": "review"},
		need:   harness.Need{Turns: true}, alone: true,
	})
	if err != nil {
		return ReviewAnswer{}, err
	}
	return ReviewAnswer{
		Text:              out.Answer,
		InputTokens:       out.Usage.InputTokens,
		OutputTokens:      out.Usage.OutputTokens,
		CacheReadTokens:   out.Usage.CacheReadTokens,
		CacheCreateTokens: out.Usage.CacheCreationTokens,
		CostUSD:           out.Usage.CostUSD,
	}, nil
}
