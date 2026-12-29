// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	toposadv "latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
)

// answerDeadline is how long an agent has for one answer when the engine sets no limit.
const answerDeadline = 5 * time.Minute

// debate holds the two sides of a review and what they have said. The engine has the
// critics speak one after the other, so there is one exchange at a time.
//
// The engine tells the author of the work only the name of the file with the criticism, by a
// path that leads nowhere from the folder of the task. So the author gets its text.
type debate struct {
	runner runner.Interface
	in     VerifyInput
	copied string // the folder with a copy of the work

	criticism string   // what a critic has said last
	exchange  []string // of the present critic with the author

	// cache is what the author has read from the cache and written into it.
	cache CacheTokens
}

// critic is the side that looks for faults. It has no memory: the engine gives it each time
// all that it needs to know.
type critic struct {
	*debate
	on harness.ID
}

// Round implements [toposadv.Critic].
func (c critic) Round(ctx context.Context, in toposadv.CriticInput) (*toposadv.CriticResult, error) {
	answer, err := c.runner.Review(ctx, runner.ReviewTurn{
		On: c.on, Prompt: toposadv.AssemblePrompt(in), Dir: c.copied, Folders: c.in.Folders, Deadline: cmp.Or(in.Deadline, answerDeadline),
	})
	if err != nil {
		return nil, err
	}
	c.criticism = answer.Text
	return &toposadv.CriticResult{
		Markdown: answer.Text,
		Tokens:   answer.InputTokens + answer.OutputTokens,
		Usage:    usageOf(answer),
		USD:      answer.CostUSD,
	}, nil
}

func usageOf(a runner.ReviewAnswer) toposadv.TokenUsage {
	return toposadv.TokenUsage{Input: a.InputTokens, Output: a.OutputTokens, CacheRead: a.CacheReadTokens, CacheCreate: a.CacheCreateTokens}
}

// author is the side that answers for the work. It speaks as the agent that did the work,
// in a copy of its session, where the harness can make one. Any other one is told the task
// and the change.
type author struct{ *debate }

// FirstRound implements [toposadv.Proposer].
func (a author) FirstRound(ctx context.Context, _ string) (*toposadv.ProposerResult, error) {
	a.exchange = nil
	return a.answer(ctx)
}

// NextRound implements [toposadv.Proposer].
func (a author) NextRound(ctx context.Context, _, _ string) (*toposadv.ProposerResult, error) {
	return a.answer(ctx)
}

// answerForm has the names that the engine and the critics look for. The engine takes the
// word "concede" for a point that is settled, but the author changes nothing here, so that a
// fault which it admits stays open for the person.
const answerForm = `Answer each point on a line of its own. Begin the line with "rebut c1-2:" where the
reviewer is wrong, and give the reason with the place in the code that shows it. Begin
it with "agree c1-2:" where the reviewer is right, and say what has to change. Take the
name of the point in the place of c1-2. You can read the code, but change nothing.`

func (a author) answer(ctx context.Context) (*toposadv.ProposerResult, error) {
	a.exchange = append(a.exchange, "# The reviewer\n\n"+a.criticism)
	turn := runner.ReviewTurn{On: a.in.Author, Folders: a.in.Folders, Reads: true, Deadline: answerDeadline}
	if h, ok := harness.Lookup(a.in.Author); ok && h.Can().Fork {
		// A session belongs to the folder in which it began.
		turn.Session, turn.Dir, turn.Model = a.in.SessionID, a.in.Cwd, a.in.Model
		turn.Prompt = "A reviewer has read the work that you have done in this session."
	} else {
		turn.Dir = a.copied
		turn.Prompt = "You answer for a change that an agent has made. A reviewer has read it.\n\n# The task\n\n" +
			buildTaskContext(a.in.TaskPrompt, a.in.Criteria) + "\n\n# The change\n\n```diff\n" + a.in.DiffPatch + "\n```"
	}
	turn.Prompt += "\n\n" + strings.Join(a.exchange, "\n\n") + "\n\n# Your answer\n\n" + answerForm

	start := time.Now()
	said, err := a.runner.Review(ctx, turn)
	if err != nil {
		return nil, fmt.Errorf("the author of the work: %w", err)
	}
	a.exchange = append(a.exchange, "# What you answered\n\n"+said.Text)
	usage := usageOf(said)
	// The engine takes these from the token budget for the author and not for a critic, and
	// a copy of a session is read whole from the cache each time.
	a.cache.Read += usage.CacheRead
	a.cache.Creation += usage.CacheCreate
	usage.CacheRead, usage.CacheCreate = 0, 0
	return &toposadv.ProposerResult{
		ForkID: "author", Response: said.Text, Usage: usage, USD: said.CostUSD, Duration: time.Since(start),
	}, nil
}
