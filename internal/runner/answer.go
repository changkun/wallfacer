// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// A Job is work for an agent at something that is no task.
type Job struct {
	At      atwork.Piece
	Folders []string // whose work it is about
	// Book gets what each agent has used that was at it, also one that failed.
	Book func(store.TurnUsageRecord)
}

// run is the job as a run of an agent, without what it is asked.
func (j Job) run(role string, activity store.SandboxActivity) agentRun {
	return agentRun{
		role: role, activity: activity, at: j.At, folders: j.Folders,
		book: func(out *agentOutput) { j.Book(out.record(activity)) },
	}
}

// An AnswerTurn is a question for an agent that has no tools.
type AnswerTurn struct {
	Job

	Activity store.SandboxActivity
	Prompt   string
	// Second has the account answer that takes over for the usual one, when there is such an
	// account. It is for a second opinion, because another model has other blind spots.
	Second bool
}

// longestAnswer is how long an agent may take for one.
const longestAnswer = 10 * time.Minute

// Answer has an agent answer a question. It runs in an empty folder. It has no tools, or, on a
// harness that cannot do that, only those that read (see harness.Harness.Toolless). So no
// other harness takes over when one is at its limit: that is [ErrLimit]. A harness that is
// not on this computer is an [*harness.NotInstalledError].
func (r *Runner) Answer(ctx context.Context, turn AnswerTurn) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, longestAnswer)
	defer cancel()
	run := turn.run(string(turn.Activity), turn.Activity)
	run.prompt, run.need, run.alone, run.second = turn.Prompt, harness.Need{Toolless: true}, true, turn.Second
	out, err := r.ask(ctx, r.settings().ChoiceFor(turn.Activity), run)
	if err != nil {
		return "", err
	}
	return out.Answer, nil
}
