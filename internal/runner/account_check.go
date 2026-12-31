// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/review"
)

// AccountCheck is what an agent said when it was asked whether it works.
type AccountCheck struct {
	Answer  string
	Verdict hooks.Outcome // empty when the answer has none
}

// CheckAccount asks an agent of an account one question. It starts the same
// program that a task would, with the credentials and models of these settings, and
// belongs to no task. An error means that the agent gave no answer.
func (r *Runner) CheckAccount(ctx context.Context, of account.ID, with envconfig.Settings, prompt string) (AccountCheck, error) {
	// Not r with other settings: tasks are reading those of r meanwhile.
	probe := &Runner{backend: r.backend, binaries: r.binaries, entered: &with, atWork: r.atWork, worktreesDir: r.worktreesDir, hosted: r.hosted}
	run := agentRun{role: "check", at: atwork.Piece{Kind: atwork.Account, ID: string(of)}, prompt: prompt, alone: true}
	if of == account.Latere {
		// Its agent works only in the folders that are shared with it, and tasks work here.
		run.dir, run.reads = r.worktreesDir, true
	}
	out, err := probe.ask(ctx, harness.Choice{Model: string(of)}, run)
	if err != nil {
		if e, ok := errors.AsType[*agentError](err); ok {
			text, _ := failureText(e)
			return AccountCheck{}, errors.New(text)
		}
		return AccountCheck{}, err
	}
	verdict, _ := review.Line(out.Answer)
	return AccountCheck{Answer: out.Answer, Verdict: verdict}, nil
}
