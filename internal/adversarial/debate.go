// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	toposadv "latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/review"
)

const (
	// answerDeadline is how long an agent has for one answer when the engine sets no limit.
	answerDeadline = 5 * time.Minute

	usualRounds = 1
)

// reason is why a debate has come to nothing, as a sentence for the person.
type reason string

func (r reason) Error() string { return string(r) }

const (
	noWindows reason = "Debate is not available on Windows."
	noForm    reason = "A reviewer did not answer in the expected form."
)

// Debate has reviewers name faults, one reviewer after the other, and the agent that did the work
// answer them, in as many rounds as the hook sets. The work passes when no fault stands.
func Debate(ctx context.Context, set hooks.Hook, work review.Work, by review.Agents) (review.Verdict, error) {
	if !Supported {
		return review.Verdict{}, noWindows
	}
	files, err := os.MkdirTemp("", "wallfacer-debate-")
	if err != nil {
		return review.Verdict{}, fmt.Errorf("make a folder for the debate: %w", err)
	}
	defer func() { _ = os.RemoveAll(files) }() // the system empties its folder for such files

	d := &debate{by: by, task: taskOf(work), changes: work.Changes, models: make([]string, by.Seats())}
	engine := &toposadv.Engine{
		StateDir: files, Cwd: work.Dir, ForkCount: by.Seats(),
		Proposer:  author{d},
		NewCritic: func(n int) toposadv.Critic { return critic{d, n - 1} },
		// The engine counts what each side says as a round. The last word is the reviewer's. It has
		// no CostCap: what a review uses never ends it.
		MaxRounds: 2*cmp.Or(set.Rounds, usualRounds) + 1,
	}
	sum, err := engine.Run(ctx)
	switch {
	case ctx.Err() != nil:
		return review.Verdict{}, ctx.Err()
	case d.failed != nil:
		return review.Verdict{}, d.failed
	case err != nil:
		logger.Runner.Warn("the engine has given up a debate", "error", err)
		return review.Verdict{}, noForm // the engine asks nobody else
	}
	return d.verdict(sum)
}

func taskOf(work review.Work) string {
	said := []string{work.Task}
	if work.Criteria != "" {
		said = append(said, "## Acceptance criteria", work.Criteria)
	}
	if len(work.Requirements) > 0 {
		said = append(said, "## What has to be true", "- "+strings.Join(work.Requirements, "\n- "))
	}
	return strings.Join(said, "\n\n")
}

// debate holds the two sides and what they have said. The engine has them speak one after the
// other, so there is one exchange at a time.
//
// The engine tells the author of the work only the name of the file with the criticism, by a
// path that leads nowhere from the folder of the task. So the author gets its text.
type debate struct {
	by            review.Agents
	task, changes string

	criticism string   // what a reviewer has said last
	named     bool     // the present reviewer has named a fault
	exchange  []string // of the present reviewer with the author
	answers   []string // of the author, to all of them
	models    []string // that the reviewers have run on
	failed    error    // the first agent that could not be asked
}

func (d *debate) ask(answer review.Answer, err error) (review.Answer, error) {
	if err != nil {
		d.failed = err // the engine ends with it
	}
	return answer, err
}

// critic is a side that looks for faults. It has no memory: the engine gives it each time all
// that it needs to know.
type critic struct {
	*debate
	seat int
}

// Round implements [toposadv.Critic].
func (c critic) Round(ctx context.Context, in toposadv.CriticInput) (*toposadv.CriticResult, error) {
	if in.Round > 1 && !c.named {
		return &toposadv.CriticResult{Markdown: c.criticism}, nil // it had nothing to say about the same work
	}
	prompt := in.SystemPrompt + "\n\n" + howToReview + "\n\n# The task\n\n" + c.task + "\n\n# The changes\n\n" + c.changes + "\n"
	for _, before := range in.PriorRoundFiles {
		text, err := os.ReadFile(before.Path)
		if err != nil {
			_, err = c.ask(review.Answer{}, fmt.Errorf("read an earlier round of the debate: %w", err))
			return nil, err
		}
		prompt += fmt.Sprintf("\n## Round %d, %s\n\n%s\n", before.Round, before.Role, text)
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(in.Deadline, answerDeadline))
	defer cancel()
	answer, err := c.ask(c.by.Review(ctx, c.seat, prompt))
	if err != nil {
		return nil, err
	}
	c.criticism, c.models[c.seat] = answer.Text, answer.Model
	if in.Round == 1 {
		c.exchange, c.named = nil, fault.MatchString(answer.Text)
	}
	return &toposadv.CriticResult{Markdown: answer.Text}, nil
}

// howToReview takes the place of what the engine tells its own reviewers with a prompt: those get
// the change as text, and are to read and run nothing else.
const howToReview = `The change is not repeated in this message. You start in the folder of the task, and the
work is already in it. Look at the change there, and at the code that calls it or is
called by it. Run a test or a command where that shows more. Do not change files. What
you change is not kept.

Answer with the document alone: a program reads it. It begins with the header
"# Critic <i> - round <n> attacks", followed by the "aspect:" line. When there is
nothing to attack, these two are all of it.`

// fault begins each one in what a reviewer has written.
var fault = regexp.MustCompile(`(?m)^## `)

// author is the side that answers for the work.
type author struct{ *debate }

// FirstRound implements [toposadv.Proposer].
func (a author) FirstRound(ctx context.Context, _ string) (*toposadv.ProposerResult, error) {
	return a.answer(ctx)
}

// NextRound implements [toposadv.Proposer].
func (a author) NextRound(ctx context.Context, _, _ string) (*toposadv.ProposerResult, error) {
	return a.answer(ctx)
}

// answerForm has the names that [debate.verdict] and the reviewers look for. The engine takes the
// word "concede" for a point that is settled, but the author changes nothing here, so a fault that
// it admits stands.
const answerForm = `Answer each point on a line of its own. Begin the line with "rebut c1-2:" where the
reviewer is wrong, and give the reason with the place in the code that shows it. Begin
it with "agree c1-2:" where the reviewer is right, and say in one sentence what has to
change. Take the name of the point in the place of c1-2. You can read the code, but
change nothing.`

func (a author) answer(ctx context.Context) (*toposadv.ProposerResult, error) {
	if !a.named {
		return &toposadv.ProposerResult{ForkID: "author"}, nil // the engine goes on to its last round all the same
	}
	a.exchange = append(a.exchange, "# The reviewer\n\n"+a.criticism)
	ctx, cancel := context.WithTimeout(ctx, answerDeadline)
	defer cancel()
	said, err := a.ask(a.by.Defend(ctx, func(knows bool) string {
		opens := "A reviewer has read the work that you have done in this session."
		if !knows {
			opens = "You answer for a change that an agent has made. A reviewer has read it.\n\n# The task\n\n" + a.task + "\n\n# The changes\n\n" + a.changes
		}
		return opens + "\n\n" + strings.Join(a.exchange, "\n\n") + "\n\n# Your answer\n\n" + answerForm
	}))
	if err != nil {
		return nil, err
	}
	a.exchange = append(a.exchange, "# What you answered\n\n"+said.Text)
	a.answers = append(a.answers, said.Text)
	return &toposadv.ProposerResult{ForkID: "author", Response: said.Text}, nil
}

// ledger is the file with every change of a fault, in the folder of a session.
func ledger(session string) string { return filepath.Join(session, "attacks.jsonl") }
