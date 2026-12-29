// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/review"
)

const (
	nothing = "# Critic 1 - round 1 attacks\n\naspect: functional-logic\n"
	attacks = nothing + "\n## c%[1]d-1 [main.go:3]\n\nclaim: the sum ignores its second operand\n\n" +
		"expected violation: add(1, 2) returns 1\n\nreproduction:\n```\ngo test -run TestAdd\n```\n"
	insists   = "# Critic 1 - round 3 attacks\n\naspect: functional-logic\n\n## c1-1 [main.go:3] (re-attack)\n\nclaim: the second operand is read and thrown away\n\nexpected violation: add(1, 2) returns 1\n\nreproduction:\n```\ngo test -run TestAdd\n```\n"
	withdraws = "# Critic 1 - round 3 attacks\n\naspect: functional-logic\n\n## c1-1 [main.go:3] (withdraw)\n\nreason: it is right\n"
)

// sides are the agents of a debate. Each reviewer has its answers, and the author those of its own.
type sides struct {
	reviewers [][]string
	author    []string
	knows     bool  // the author remembers its work
	tokens    int   // that each answer costs
	gone      error // that a reviewer cannot be asked

	asked []string // of the author
	told  []string // the reviewers
}

func (s *sides) Seats() int { return len(s.reviewers) }

func (s *sides) Review(_ context.Context, seat int, prompt string) (review.Answer, error) {
	s.told = append(s.told, prompt)
	if len(s.reviewers[seat]) == 0 {
		return review.Answer{}, s.gone
	}
	text := s.reviewers[seat][0]
	s.reviewers[seat] = s.reviewers[seat][1:]
	return review.Answer{Text: text, Model: fmt.Sprintf("model %d", seat+1), Usage: harness.Usage{InputTokens: s.tokens}}, nil
}

func (s *sides) Defend(_ context.Context, prompt func(bool) string) (review.Answer, error) {
	s.asked = append(s.asked, prompt(s.knows))
	text := s.author[0]
	s.author = s.author[1:]
	return review.Answer{Text: text, Usage: harness.Usage{InputTokens: s.tokens, CacheReadTokens: 1 << 20}}, nil
}

func debate(t *testing.T, s *sides, set hooks.Hook) (review.Verdict, error) {
	t.Helper()
	if !adversarial.Supported {
		t.Skip("the engine does not run on this system")
	}
	return adversarial.Debate(t.Context(), set, review.Work{
		Task: "make add return the sum", Criteria: "add(1, 2) is 3", Requirements: []string{"Zero is added too"}, Dir: t.TempDir(),
		Patch: func(context.Context) (string, error) { return "+return a", nil },
	}, s)
}

// What each side has said is one sentence for the person, and a fault stands unless its reviewer
// takes it back.
func TestDebate_WhatAFaultComesTo(t *testing.T) {
	t.Parallel()
	first := fmt.Sprintf(attacks, 1)
	for name, c := range map[string]struct {
		reviewer, author []string
		want             hooks.Outcome
		fault            review.Fault
	}{
		"nothing was found": {reviewer: []string{nothing}, want: hooks.Passed},
		"the agent admits it": {
			reviewer: []string{first, nothing}, author: []string{"agree c1-1: add has to use both"}, want: hooks.Failed,
			fault: review.Fault{Says: "The sum ignores its second operand.", Answer: "Add has to use both.", State: review.Agreed},
		},
		"the reviewer insists": {
			reviewer: []string{first, insists}, author: []string{"Here is my answer.\n\n**rebut c1-1:** main.go:7 adds it\nin a second step"}, want: hooks.Failed,
			fault: review.Fault{Says: "The second operand is read and thrown away.", Answer: "main.go:7 adds it in a second step.", State: review.Disputed},
		},
		"the reviewer takes it back": {
			reviewer: []string{first, withdraws}, author: []string{"rebut c1-1: main.go:7 adds it"}, want: hooks.Passed,
			fault: review.Fault{Says: "The sum ignores its second operand.", Answer: "main.go:7 adds it.", State: review.Withdrawn},
		},
		"how it is seen is long": { // the engine keeps the texts in a file of their own
			reviewer: []string{strings.Replace(first, "go test", strings.Repeat("go build ./...\n", 5000)+"go test", 1), nothing}, author: []string{"agree c1-1: yes"}, want: hooks.Failed,
			fault: review.Fault{Says: "The sum ignores its second operand.", Answer: "Yes.", State: review.Agreed},
		},
		"the agent leaves it out": {
			reviewer: []string{first, insists}, author: []string{"I do not know."}, want: hooks.Failed,
			fault: review.Fault{Says: "The second operand is read and thrown away."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v, err := debate(t, &sides{reviewers: [][]string{c.reviewer}, author: c.author}, hooks.Hook{Review: hooks.Debate})
			if err != nil {
				t.Fatal(err)
			}
			want := review.Verdict{Outcome: c.want, Votes: []review.Vote{{Model: "model 1", Outcome: c.want}}}
			if c.fault.Says != "" {
				c.fault.File, c.fault.Line = "main.go", 3
				want.Votes[0].Faults = []review.Fault{c.fault}
			}
			for i := range v.Votes[0].Faults {
				if shown := &v.Votes[0].Faults[i].Shown; !strings.Contains(*shown, "add(1, 2) returns 1") || !strings.Contains(*shown, "TestAdd") {
					t.Errorf("the agent does not learn how the fault is seen: %q", *shown)
				} else {
					*shown = ""
				}
			}
			if !reflect.DeepEqual(v, want) {
				t.Errorf("got  %+v\nwant %+v", v, want)
			}
		})
	}
}

// The author reads what the reviewer has written, and later also what both have said since. The
// reviewer remembers nothing, so it gets that too. Without its session the author is told the task
// and the change.
func TestDebate_WhoKnowsWhat(t *testing.T) {
	t.Parallel()
	for name, knows := range map[string]bool{"in its session": true, "in a new one": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &sides{reviewers: [][]string{{fmt.Sprintf(attacks, 1), insists, insists}}, author: []string{"rebut c1-1: answer 1", "rebut c1-1: answer 2"}, knows: knows}
			if _, err := debate(t, s, hooks.Hook{Review: hooks.Debate, Rounds: 2}); err != nil {
				t.Fatal(err)
			}
			if len(s.asked) != 2 || len(s.told) != 3 {
				t.Fatalf("the author answered %d times to %d turns of the reviewer, want 2 to 3", len(s.asked), len(s.told))
			}
			for i, prompt := range s.asked {
				if told := strings.Contains(prompt, "make add return the sum") && strings.Contains(prompt, "+return a"); told == knows {
					t.Errorf("answer %d has the task and the change in its prompt: %v", i+1, told)
				}
				if !strings.Contains(prompt, "the sum ignores its second operand") || !strings.Contains(prompt, `"rebut c1-2:"`) {
					t.Errorf("answer %d does not know what the reviewer wrote, or in which form to answer:\n%s", i+1, prompt)
				}
			}
			for _, said := range []string{"answer 1", "read and thrown away"} {
				if strings.Contains(s.asked[0], said) || !strings.Contains(s.asked[1], said) {
					t.Errorf("%q is not in the second prompt of the author alone", said)
				}
			}
			for _, needed := range []string{"add(1, 2) is 3", "Zero is added too", "+return a"} {
				if !strings.Contains(s.told[0], needed) {
					t.Errorf("the reviewer is not told %q", needed)
				}
			}
			if !strings.Contains(s.told[1], "answer 1") || !strings.Contains(s.told[2], "answer 2") {
				t.Error("the reviewer does not get what the author has answered")
			}
		})
	}
}

// Each reviewer has a vote, and the second hears nothing of what was said to the first.
func TestDebate_EachReviewerHasAVote(t *testing.T) {
	t.Parallel()
	s := &sides{reviewers: [][]string{{nothing}, {fmt.Sprintf(attacks, 2), nothing}}, author: []string{"rebut c2-1: it adds both"}}
	v, err := debate(t, s, hooks.Hook{Review: hooks.Debate})
	if err != nil {
		t.Fatal(err)
	}
	if v.Outcome != hooks.Failed || len(v.Votes) != 2 || v.Votes[0].Outcome != hooks.Passed || v.Votes[1].Outcome != hooks.Failed || v.Votes[1].Model != "model 2" {
		t.Errorf("got %+v", v)
	}
}

// Work about which nobody knows enough does not pass, and the person learns why.
func TestDebate_NoResult(t *testing.T) {
	t.Parallel()
	v, err := debate(t, &sides{reviewers: [][]string{{fmt.Sprintf(attacks, 1), withdraws}, {nothing}}, author: []string{"rebut c1-1: no"}, tokens: 400}, hooks.Hook{Review: hooks.Debate, Tokens: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if v.Outcome != hooks.Impossible || v.Votes[1].Outcome != hooks.Impossible || v.Votes[1].Says != "The token limit was reached before the reviewers were done." {
		t.Errorf("at the limit: %+v", v)
	}

	gone := errors.New("the account is gone")
	if _, err := debate(t, &sides{reviewers: [][]string{{}}, gone: gone}, hooks.Hook{Review: hooks.Debate}); !errors.Is(err, gone) {
		t.Errorf("without a reviewer: %v", err)
	}
	if _, err := debate(t, &sides{reviewers: [][]string{{"It looks fine to me."}}}, hooks.Hook{Review: hooks.Debate}); err == nil || err.Error() != "A reviewer did not answer in the expected form." {
		t.Errorf("in another form: %v", err)
	}
}

// Of a change that is longer than an agent can read the reviewer gets the beginning, and hears that
// there is more.
func TestDebate_ALongChange(t *testing.T) {
	t.Parallel()
	if !adversarial.Supported {
		t.Skip("the engine does not run on this system")
	}
	s := &sides{reviewers: [][]string{{nothing}}}
	long := func(context.Context) (string, error) {
		return "+the first line\n" + strings.Repeat("ü", constants.MaxDiffBytes/2) + "the last line", nil
	}
	v, err := adversarial.Debate(t.Context(), hooks.Hook{Review: hooks.Debate}, review.Work{Task: "add a line", Dir: t.TempDir(), Patch: long}, s)
	if err != nil || v.Outcome != hooks.Passed {
		t.Fatalf("the work %s (%v)", v.Outcome, err)
	}
	if told := s.told[0]; !strings.Contains(told, "+the first line") || !strings.Contains(told, "(diff truncated)") || strings.Contains(told, "the last line") || !utf8.ValidString(told) {
		t.Errorf("the reviewer is told %d bytes", len(told))
	}
}
