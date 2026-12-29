// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package review_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/review"
)

// jury answers for each seat with a text of its own, or with an error when that is empty. All
// of them have been asked before one answers.
type jury struct {
	answers []string
	asked   sync.WaitGroup

	mu      sync.Mutex
	prompts []string
}

func (j *jury) Defend(context.Context, func(bool) string) (review.Answer, error) {
	return review.Answer{}, errors.New("nobody asks the agent that did the work")
}

var errSilent = errors.New("the agent took too long")

func (j *jury) Seats() int { return len(j.answers) }

func (j *jury) Review(_ context.Context, seat int, prompt string) (review.Answer, error) {
	j.mu.Lock()
	j.prompts = append(j.prompts, prompt)
	j.mu.Unlock()
	j.asked.Done()
	j.asked.Wait()
	if j.answers[seat] == "" {
		return review.Answer{Model: "none"}, errSilent
	}
	return review.Answer{Text: j.answers[seat], Model: "opus"}, nil
}

func judged(t *testing.T, set hooks.Hook, work review.Work, answers ...string) (review.Verdict, []string) {
	t.Helper()
	by := &jury{answers: answers}
	by.asked.Add(len(answers))
	v, err := review.ByVote(prompts.Default.Review)(t.Context(), set, work, by)
	if err != nil || len(v.Votes) != len(answers) {
		t.Fatalf("%+v, %v", v, err)
	}
	return v, by.prompts
}

const (
	pass = `{"requirements": [], "faults": [], "verdict": "PASS"}`
	fail = `{"faults": [{"file": "a.go", "line": 3, "says": "the sum ignores its second operand"}], "verdict": "FAIL"}`
)

// More than half of the reviewers have to pass the work, or all of them. One without an answer
// passes nothing, and when it hangs on those nobody knows.
func TestByVote_WhoHasToPassTheWork(t *testing.T) {
	for _, c := range []struct {
		name    string
		all     bool
		answers []string
		want    hooks.Outcome
	}{
		{"one passes", false, []string{pass}, hooks.Passed},
		{"one fails", false, []string{fail}, hooks.Failed},
		{"one is silent", false, []string{""}, hooks.Impossible},
		{"two of three", false, []string{pass, fail, pass}, hooks.Passed},
		{"one of three", false, []string{fail, fail, pass}, hooks.Failed},
		{"half of them", false, []string{pass, fail}, hooks.Failed},
		{"all are wanted", true, []string{pass, fail, pass}, hooks.Failed},
		{"all pass", true, []string{pass, pass, pass}, hooks.Passed},
		{"two pass and one is silent", false, []string{pass, "", pass}, hooks.Passed},
		{"it hangs on the silent one", false, []string{pass, "", fail}, hooks.Impossible},
		{"two fail and one is silent", false, []string{fail, "", fail}, hooks.Failed},
		{"all are wanted and one is silent", true, []string{pass, "", pass}, hooks.Impossible},
		{"one has failed it, whatever the silent one says", true, []string{fail, "", pass}, hooks.Failed},
	} {
		if v, _ := judged(t, hooks.Hook{All: c.all}, review.Work{}, c.answers...); v.Outcome != c.want {
			t.Errorf("%s: %q, want %q", c.name, v.Outcome, c.want)
		}
	}
}

// What a reviewer has found becomes sentences, with who has found it.
func TestByVote_WhatAnAnswerSays(t *testing.T) {
	needs := review.Work{Requirements: []string{"The theme stays", "Names keep their commas"}}
	fault := func(says string) []review.Fault { return []review.Fault{{Says: says}} }
	for _, c := range []struct {
		answer string
		want   review.Vote
	}{
		{pass, review.Vote{Outcome: hooks.Passed}},
		{"I looked at all of it.\n\n```json\n" + fail + "\n```\nThat is {all}.", review.Vote{Outcome: hooks.Failed, Faults: []review.Fault{{File: "a.go", Line: 3, Says: "The sum ignores its second operand."}}}},
		{
			`{"requirements": [{"number": 2, "met": false, "why": "they are\n  cut"}, {"number": 1, "met": true}, {"number": 3, "met": false}], "verdict": "PASS"}`,
			review.Vote{Outcome: hooks.Failed, Requirements: []review.Requirement{{Says: "Names keep their commas", Why: "They are cut."}, {Says: "The theme stays", Met: true}}},
		},
		// A fault counts, whatever the verdict is, and a name in the code keeps its first letter.
		{`{"faults": [{"file": "", "line": -1, "says": "app.start() is never called!"}, {"says": " "}], "verdict": "PASS"}`, review.Vote{Outcome: hooks.Failed, Faults: fault("app.start() is never called!")}},
		{`{"faults": [], "verdict": "FAIL"}`, review.Vote{Outcome: hooks.Failed, Says: "It gave no reason."}},
		{`{"faults": []}`, review.Vote{Outcome: hooks.Impossible, Says: `{"faults": []}.`}},
		// Without the form its last line counts.
		{"It holds.\n\n**PASS**", review.Vote{Outcome: hooks.Passed, Says: "It holds."}},
		{"The tests print PASS, but the theme\nis lost.\nFAIL", review.Vote{Outcome: hooks.Failed, Says: "The tests print PASS, but the theme is lost."}},
		{"I could not find the folder", review.Vote{Outcome: hooks.Impossible, Says: "I could not find the folder."}},
	} {
		c.want.Model = "opus"
		if v, _ := judged(t, hooks.Hook{}, needs, c.answer); !reflect.DeepEqual(v.Votes[0], c.want) {
			t.Errorf("%s\nbecame %+v\nwant   %+v", c.answer, v.Votes[0], c.want)
		}
	}
	v, _ := judged(t, hooks.Hook{}, needs, "")
	if want := (review.Vote{Model: "none", Outcome: hooks.Impossible, Says: "The agent took too long."}); !reflect.DeepEqual(v.Votes[0], want) {
		t.Errorf("a silent reviewer became %+v, want %+v", v.Votes[0], want)
	}
}

func TestByVote_EveryReviewerKnowsTheSame(t *testing.T) {
	_, asked := judged(t, hooks.Hook{}, review.Work{
		Task: "Keep the theme.", Criteria: "Also in Safari.", Requirements: []string{"The theme stays", "Names keep their commas"},
		Report: "I stored it.", Evidence: "/task/evidence.json", Changes: "Run git diff.",
	}, pass, pass, pass)
	for _, prompt := range asked {
		for _, part := range []string{"Keep the theme.", "Also in Safari.", "1. The theme stays\n2. Names keep their commas", "I stored it.", "/task/evidence.json", "Run git diff."} {
			if !strings.Contains(prompt, part) {
				t.Errorf("a reviewer is not told %q:\n%s", part, prompt)
			}
		}
	}
}

func TestByVote_IsStopped(t *testing.T) {
	ctx, stop := context.WithCancelCause(t.Context())
	why := errors.New("the person stopped it")
	stop(why)
	by := &jury{answers: []string{""}}
	by.asked.Add(1)
	if v, err := review.ByVote(prompts.Default.Review)(ctx, hooks.Hook{}, review.Work{}, by); !errors.Is(err, why) {
		t.Errorf("%+v, %v, want what stopped it", v, err)
	}
}

func TestLine(t *testing.T) {
	for answer, want := range map[string]hooks.Outcome{
		"PASS": hooks.Passed, "Result: **PASS**": hooks.Passed, "All is well. Passed": hooks.Passed, "**FAIL**\n": hooks.Failed, "PASS\n\nno: FAILED": hooks.Failed,
		"The work is complete. **PASS**.": hooks.Passed, "Verdict: FAILED!": hooks.Failed, "result: **passed** \u2705\r\n": hooks.Passed,
		"**FAIL**\n" + strings.Repeat("log line\n", 40): hooks.Failed, "It says **PASS**, but it is broken. **FAIL**": hooks.Failed,
		"**PASS** is what I would say if it built": "", "All 10 tests passed. All is well.": "",
		"not PASS": "", "BYPASS": "", "--- PASS: TestX": "", "": "",
	} {
		if got, said := review.Line(answer); got != want || said != (want != "") {
			t.Errorf("%q is %q, %v, want %q", answer, got, said, want)
		}
	}
}

// The agent that did the work hears what those have against it who have not passed it.
func TestAgainst(t *testing.T) {
	v := review.Verdict{Outcome: hooks.Failed, Votes: []review.Vote{
		{Outcome: hooks.Passed, Faults: []review.Fault{{Says: "Withdrawn long ago.", State: review.Withdrawn}}},
		{Outcome: hooks.Impossible, Says: "The agent took too long."},
		{Outcome: hooks.Failed, Requirements: []review.Requirement{{Says: "The theme stays", Met: true}, {Says: "Names keep their commas", Why: "They are cut."}}, Faults: []review.Fault{
			{File: "a.go", Line: 3, Says: "The sum is wrong.", Shown: "go test -run TestAdd", Answer: "It is right.", State: review.Disputed},
			{File: "b.go", Says: "It is never called."},
			{Says: "Nobody hears of this.", State: review.Withdrawn},
		}},
		{Outcome: hooks.Failed, Says: "It gave no reason.", Faults: []review.Fault{{File: "b.go", Says: "It is never called."}}},
	}}
	want := "- Not met: Names keep their commas. They are cut.\n" +
		"- a.go:3: The sum is wrong.\n  go test -run TestAdd\n" +
		"- b.go: It is never called.\n" +
		"- It gave no reason."
	if got := v.Against(); got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
	if got, want := v.Votes[2].String(), "The work does not pass.\nNot met: Names keep their commas. They are cut.\na.go:3: The sum is wrong. Answer: It is right.\n"+
		"b.go: It is never called.\nNobody hears of this. The reviewer has withdrawn this."; got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
}

// A problem counts once, whoever has named it, also when the work has passed by a majority.
func TestProblems(t *testing.T) {
	cut, comma := review.Fault{File: "a.go", Line: 3, Says: "The sum is wrong."}, "Names keep their commas"
	v := review.Verdict{Outcome: hooks.Passed, Votes: []review.Vote{
		{Outcome: hooks.Passed, Requirements: []review.Requirement{{Says: comma, Met: true}}},
		{Outcome: hooks.Failed, Says: "It is not good.", Requirements: []review.Requirement{{Says: comma, Why: "They are cut."}}, Faults: []review.Fault{
			cut, {File: "a.go", Line: 9, Says: cut.Says}, {Says: "Nobody hears of this.", State: review.Withdrawn},
		}},
		{Outcome: hooks.Failed, Requirements: []review.Requirement{{Says: comma, Why: "They are lost."}}, Faults: []review.Fault{
			{File: cut.File, Line: cut.Line, Says: cut.Says, Answer: "It is right.", State: review.Disputed},
		}},
	}}
	if got := v.Problems(); got != 3 {
		t.Errorf("%d problems, want the requirement and the fault in two lines", got)
	}
}
