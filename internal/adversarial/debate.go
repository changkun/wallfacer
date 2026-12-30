// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/review"
)

const usualRounds = 1

const (
	noWindows = "Debate is not available on Windows."
	noForm    = "A reviewer did not answer in the expected form."
)

// Debate has reviewers name faults, one reviewer after the other, and the agent that did the work
// answer them, in as many rounds as the hook sets. The work passes when no fault stands.
func Debate(ctx context.Context, set hooks.Hook, work review.Work, by review.Agents) (review.Verdict, error) {
	if !Supported {
		return review.Verdict{}, errors.New(noWindows)
	}
	var v review.Verdict
	for seat := range by.Seats() {
		e := &exchange{by: by, work: work, seat: seat}
		vote, err := e.hold(ctx, cmp.Or(set.Rounds, usualRounds))
		if ctx.Err() != nil {
			return review.Verdict{}, ctx.Err()
		}
		if err != nil {
			return review.Verdict{}, err
		}
		v.Votes = append(v.Votes, vote)
	}
	v.Outcome = review.Decide(v.Votes, len(v.Votes))
	return v, nil
}

// exchange is what one reviewer and the author of the work say to each other. The other reviewers
// hear nothing of it.
type exchange struct {
	by   review.Agents
	work review.Work
	seat int

	model  string // that the reviewer has run on
	faults []*fault
	said   []string // by both, in turn
}

// fault is one that the reviewer has named. Its texts are as the reviewer has written them last.
type fault struct {
	name               string
	says, where, shown string
	withdrawn          bool
	answer             reply
}

// hold returns the vote of the reviewer. The first and the last word are the reviewer's. When it
// has nothing against the work, or nothing any more, nobody is asked again.
func (e *exchange) hold(ctx context.Context, rounds int) (review.Vote, error) {
	err := e.review(ctx)
	for range rounds {
		if err != nil || len(e.open()) == 0 {
			break
		}
		if err = e.defend(ctx); err == nil {
			err = e.review(ctx)
		}
	}
	vote := e.vote()
	if errors.Is(err, ask.ErrForm) {
		logger.Runner.Warn("a reviewer in a debate could not be read twice", "model", e.model, "error", err)
		vote.Outcome, vote.Says = hooks.Impossible, noForm
		return vote, nil
	}
	return vote, err
}

// review has the reviewer look at the work, and at what the author has answered.
func (e *exchange) review(ctx context.Context) error {
	var answer review.Answer
	points, err := ask.For(ctx, func(ctx context.Context, prompt string) (string, error) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var err error
		answer, err = e.by.Review(ctx, e.seat, prompt)
		e.model = answer.Model
		return answer.Text, err
	}, func(wrong string) string { return e.askReviewer(wrong, answer.Text) }, e.read)
	if err == nil {
		e.apply(points)
	}
	return err
}

// defend has the author answer the faults that are open.
func (e *exchange) defend(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	answer, err := e.by.Defend(ctx, e.askAuthor)
	if err != nil {
		return err
	}
	to := repliesIn(answer.Text)
	for _, f := range e.faults {
		if said, has := to[f.name]; has {
			f.answer = said
		}
	}
	e.said = append(e.said, "The agent that did the work:\n\n"+answer.Text)
	return nil
}

// apply changes the faults by what the reviewer has said. One that it keeps stands, also when it
// withdraws the same one: an answer that says both is no reason to let work through.
func (e *exchange) apply(points []point) {
	kept := map[*fault]bool{}
	said := []string{"The reviewer:"}
	for _, p := range points {
		about := e.named(p.names)
		if p.verb == naming {
			f := &fault{name: fmt.Sprintf("F%d", len(e.faults)+1)}
			e.faults = append(e.faults, f)
			about = []*fault{f}
		}
		for _, f := range about {
			said = append(said, p.about(f.name))
			if p.verb == withdrawing {
				f.withdrawn = !kept[f]
				continue
			}
			kept[f], f.withdrawn = true, false
			f.says, f.where, f.shown = cmp.Or(p.says, f.says), cmp.Or(p.where, f.where), p.proof(f.shown)
		}
	}
	e.said = append(e.said, paragraphs(said...))
}

// named returns the faults with these names.
func (e *exchange) named(all []string) (found []*fault) {
	for _, name := range all {
		for _, f := range e.faults {
			if f.name == name {
				found = append(found, f)
			}
		}
	}
	return found
}

// open returns the names of the faults that the reviewer has not withdrawn.
func (e *exchange) open() (all []string) {
	for _, f := range e.faults {
		if !f.withdrawn {
			all = append(all, f.name)
		}
	}
	return all
}

func (e *exchange) vote() review.Vote {
	v := review.Vote{Model: e.model, Outcome: hooks.Passed}
	for _, f := range e.faults {
		v.Faults = append(v.Faults, f.found())
		if !f.withdrawn {
			v.Outcome = hooks.Failed
		}
	}
	return v
}

// found is the fault for the person, and for the agent that puts it right.
func (f *fault) found() review.Fault {
	is := review.Fault{Says: review.Sentence(f.says), Answer: f.answer.says}
	is.File, is.Line = placeIn(f.where)
	if f.shown != "" {
		is.Shown = "Seen by: " + f.shown
	}
	switch {
	case f.withdrawn:
		is.State = review.Withdrawn
	case f.answer.agrees:
		is.State = review.Agreed
	case f.answer.says != "":
		is.State = review.Disputed
	}
	return is
}
