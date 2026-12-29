// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package review

import (
	"context"
	"errors"
	"sync"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/prompts"
)

// mostFaults is how many faults a reviewer is asked for.
const mostFaults = 10

// ByVote is the [Judge] that has each reviewer look at the work at the same time, without knowing
// of the others. It passes when most of them pass it, or all when that is set. One reviewer alone
// decides.
func ByVote(prompt func(prompts.ReviewData) string) Judge {
	return func(ctx context.Context, set hooks.Hook, work Work, by Agents) (Verdict, error) {
		votes := make([]Vote, by.Seats())
		asked := prompt(prompts.ReviewData{
			Task: work.Task, Criteria: work.Criteria, Requirements: work.Requirements, Report: work.Report, Evidence: work.Evidence,
			Diff: work.Changes, Most: mostFaults,
		})
		var all sync.WaitGroup
		for seat := range votes {
			all.Go(func() {
				answer, err := by.Review(ctx, seat, asked)
				votes[seat] = read(answer.Text, work.Requirements)
				votes[seat].Model = answer.Model
				if err != nil {
					votes[seat] = Vote{Model: answer.Model, Outcome: hooks.Impossible, Says: Sentence(err.Error())}
				}
			})
		}
		all.Wait()
		if errors.Is(ctx.Err(), context.Canceled) {
			return Verdict{}, context.Cause(ctx)
		}
		needed := len(votes)/2 + 1
		if set.All {
			needed = len(votes)
		}
		return Verdict{Outcome: decide(votes, needed), Votes: votes}, nil
	}
}
