// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial_test

import (
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/review"
)

// A reviewer is understood at once, whatever its model puts around the words of the form.
func TestDebate_HowAFaultIsWritten(t *testing.T) {
	t.Parallel()
	const says, shown = "The sum ignores its second operand.", "Seen by: add(1, 2) returns 1\ngo test -run TestAdd"
	fault := func(says, file string, line int, shown string) review.Fault {
		return review.Fault{Says: says, File: file, Line: line, Shown: shown}
	}
	usual := []review.Fault{fault(says, "main.go", 3, shown)}
	fenced := "FAULT: the sum ignores its second operand\nWHERE: main.go:3\nSHOWN:\n```sh\nadd(1, 2) returns 1\ngo test -run TestAdd\n```\n"
	for name, c := range map[string]struct {
		answer string
		want   []review.Fault
	}{
		"as it is asked for":           {attacks, usual},
		"text around it":               {"I have looked at all of it, and there is something.\n\n" + attacks[:len(attacks)-1] + "\n", usual},
		"a fence around it":            {"Here it is:\n\n```text\n" + attacks + "```\n", usual},
		"a fence in a fence":           {"````\n" + fenced + "````\n", usual},
		"a fence around the command":   {fenced, usual},
		"line ends of Windows":         {strings.ReplaceAll(fenced, "\n", "\r\n"), usual},
		"a heading":                    {"# Review\n\n### FAULT: the sum ignores its second operand\n\n**WHERE:** `main.go:3`\n\n**SHOWN:** add(1, 2) returns 1\ngo test -run TestAdd", usual},
		"a heading of its own":         {"## Fault 1\n\nthe sum ignores its second operand\n\nWhere: main.go, line 3\n\nShown: add(1, 2) returns 1\ngo test -run TestAdd", usual},
		"a list":                       {"1. **Fault:** the sum ignores its second operand\n   - Where: main.go#L3\n   - Shown: add(1, 2) returns 1\ngo test -run TestAdd", usual},
		"a name of its own":            {strings.Replace(attacks, "FAULT:", "FAULT F1:", 1), usual},
		"with the words for none":      {attacks + "\nNO FAULTS", usual},
		"with none before":             {"FAULT: none\n\n" + attacks, usual},
		"without a place":              {"FAULT: the sum ignores its second operand\nSHOWN: add(1, 2) returns 1\ngo test -run TestAdd", []review.Fault{fault(says, "", 0, shown)}},
		"a place with brackets":        {"FAULT: a is wrong\nWHERE: `[id]/page.tsx:3`", []review.Fault{fault("A is wrong.", "[id]/page.tsx", 3, "")}},
		"without how it is seen":       {"FAULT: the sum ignores its second operand\nWHERE: main.go", []review.Fault{fault(says, "main.go", 0, "")}},
		"without a sentence":           {"FAULT:\nWHERE: main.go:3\nSHOWN: the sum ignores its second operand\n\nadd(1, 2) returns 1\ngo test -run TestAdd", usual},
		"with more than a sentence":    {"FAULT: the sum ignores\nits second operand\n\nadd(1, 2) returns 1\ngo test -run TestAdd\nWHERE: main.go:3", usual},
		"the name of a field again":    {"FAULT: the sum ignores its second operand\nWHERE: main.go:3\nSHOWN: this file\nwhere: x\nshown: y", []review.Fault{fault(says, "main.go", 3, "Seen by: this file\nwhere: x\nshown: y")}},
		"two of them":                  {"FAULT: a is wrong\nFAULT: b is wrong", []review.Fault{fault("A is wrong.", "", 0, ""), fault("B is wrong.", "", 0, "")}},
		"a word that begins like this": {"FAULT: a is wrong\nSHOWN: x\nFault-tolerant code would not\nFaults: 3", []review.Fault{fault("A is wrong.", "", 0, "Seen by: x\nFault-tolerant code would not\nFaults: 3")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &sides{reviewers: [][]string{{c.answer, "KEEP F1"}}, author: []string{""}}
			v := debate(t, s, hooks.Hook{})
			if s.who != "1a1" || v.Outcome != hooks.Failed || !reflect.DeepEqual(v.Votes[0].Faults, c.want) {
				t.Errorf("after %s: %s\ngot  %+v\nwant %+v", s.who, v.Outcome, v.Votes[0].Faults, c.want)
			}
		})
	}
}

// Work passes only by the words of the form. Everything else is asked about once more, with what
// was wrong and what the reviewer had answered.
func TestDebate_HowNothingIsWritten(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"alone": nothing, "in bold": "**No faults.**", "as a heading": "## NO FAULTS\n\nI have read all of it.", "at the end": "I have read all of it.\r\n\r\nNo faults found\r\n",
		"in a fence": "Here it is:\n\n```\nNO FAULTS\n```\n", "after an empty form": "FAULT: none\nWHERE: n/a\n\nNO FAULTS",
	} {
		s := &sides{reviewers: [][]string{{answer}}}
		if v := debate(t, s, hooks.Hook{}); v.Outcome != hooks.Passed || len(v.Votes[0].Faults) > 0 {
			t.Errorf("%s: %+v", name, v)
		}
	}
	for name, answer := range map[string]string{
		"empty": "", "a fence alone": "```\n\n```", "praise": "It looks fine to me.", "a form without a fault": "FAULT: none", "a verdict of another form": `{"faults": [], "verdict": "PASS"}`,
		"with an exception": "NO FAULTS, except in main.go", "a doubt": "I am not sure that there are\nNO FAULTS\nbecause the folder was empty.", "a quote": "The task says:\n> NO FAULTS",
		"a fault without a colon": "FAULT (high) the sum is wrong\n\nNO FAULTS", "a fault in a quote": "> FAULT: the sum is wrong\n\nNO FAULTS",
		"a fault without words": "FAULT:\nWHERE: main.go:3\n\nNO FAULTS", "a decision about nothing": "WITHDRAW F1: it is right\n\nNO FAULTS", "a heading for all": "FAULTS:\n1. the sum is wrong",
	} {
		s := &sides{reviewers: [][]string{{answer, nothing}}}
		if v := debate(t, s, hooks.Hook{}); v.Outcome != hooks.Passed || s.who != "11" {
			t.Errorf("%s: %s after %s, want that the reviewer is asked once more", name, v.Outcome, s.who)
		} else if again := s.told[1]; !strings.Contains(again, "could not be read") || !strings.Contains(again, answer) || !strings.Contains(again, "git diff main") || !strings.Contains(again, "FAULT: what goes wrong") {
			t.Errorf("%s: the reviewer is asked again without what it needs:\n%s", name, again)
		}

		s = &sides{reviewers: [][]string{{answer, answer}}}
		want := review.Verdict{Outcome: hooks.Impossible, Votes: []review.Vote{{Model: "model 1", Outcome: hooks.Impossible, Says: noForm}}}
		if v := debate(t, s, hooks.Hook{}); !reflect.DeepEqual(v, want) {
			t.Errorf("%s, twice: %+v, want %+v", name, v, want)
		}
	}
}

// A fault that was named goes only by the decision of its reviewer, in the words of the form.
func TestDebate_HowADecisionIsWritten(t *testing.T) {
	t.Parallel()
	const two = "FAULT: a is wrong\nFAULT: b is wrong\n"
	for name, c := range map[string]struct {
		answers []string // the later ones of the reviewer
		want    hooks.Outcome
		states  string // of the two faults: withdrawn or standing
		who     string
	}{
		"both go":                  {[]string{"WITHDRAW F1: yes\nWITHDRAW F2: yes"}, hooks.Passed, "ww", "1a1"},
		"both in a line":           {[]string{"### Withdrawn F1 and F2 - they are right\n\nNO FAULTS"}, hooks.Passed, "ww", "1a1"},
		"in bold and a fence":      {[]string{"Done.\r\n```\r\n- **WITHDRAW F1**: yes\r\n- **WITHDRAW [F2]:** yes\r\n```"}, hooks.Passed, "ww", "1a1"},
		"with a full stop":         {[]string{"Withdraw F1. It is right.\nWithdraw F2."}, hooks.Passed, "ww", "1a1"},
		"one is left out":          {[]string{"WITHDRAW F1: yes"}, hooks.Failed, "ws", "1a1"},
		"one is named as at first": {[]string{"WITHDRAW F1: yes\nFAULT F2: b is still wrong"}, hooks.Failed, "ws", "1a1"},
		"a new one":                {[]string{"WITHDRAW F1, F2: yes\nFAULT: c is wrong"}, hooks.Failed, "wws", "1a1"},
		"no word of the form":      {[]string{"All of it is right.", "WITHDRAW F1, F2: yes"}, hooks.Passed, "ww", "1a11"},
		"nothing found":            {[]string{nothing, "KEEP F1"}, hooks.Failed, "ss", "1a11"},
		"one that is not there":    {[]string{"WITHDRAW F1, F2, F3: yes", "WITHDRAW F1: yes"}, hooks.Failed, "ws", "1a11"},
		"a condition":              {[]string{"WITHDRAW F1 and F2 when the test passes", "KEEP F2"}, hooks.Failed, "ss", "1a11"},
		"a quote":                  {[]string{"> WITHDRAW F1, F2: yes", insists}, hooks.Failed, "ss", "1a11"},
		"unreadable twice":         {[]string{"All of it is right.", nothing}, hooks.Impossible, "ss", "1a11"},
		"empty twice":              {[]string{"", ""}, hooks.Impossible, "ss", "1a11"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &sides{reviewers: [][]string{append([]string{two}, c.answers...)}, author: []string{"1. REBUT F1 and F2: no"}}
			v := debate(t, s, hooks.Hook{})
			states := ""
			for i, f := range v.Votes[0].Faults {
				if f.Stands() {
					states += "s"
				} else {
					states += "w"
				}
				if i < 2 && f.Answer != "No." {
					t.Errorf("the answer to %s is %q", f.Says, f.Answer)
				}
			}
			if v.Outcome != c.want || v.Votes[0].Outcome != c.want || states != c.states || s.who != c.who {
				t.Errorf("%s with %s after %s, want %s with %s after %s", v.Outcome, states, s.who, c.want, c.states, c.who)
			}
			if says := v.Votes[0].Says; (says == noForm) != (c.want == hooks.Impossible) {
				t.Errorf("the vote says %q", says)
			}
		})
	}
}

// A reviewer that nobody understands has no vote, and the others are asked all the same: a fault
// that one of them names is worth more to the agent than that the review was not possible.
func TestDebate_TheOthersAreHeard(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		third []string
		want  hooks.Outcome
	}{
		"who find nothing": {[]string{nothing}, hooks.Impossible},
		"who find a fault": {[]string{attacks, insists}, hooks.Failed},
	} {
		s := &sides{reviewers: [][]string{{nothing}, {"Hm.", "Hm."}, c.third}, author: []string{"REBUT F1: no"}}
		v := debate(t, s, hooks.Hook{})
		third := c.want
		if third == hooks.Impossible {
			third = hooks.Passed
		}
		if v.Outcome != c.want || v.Votes[0].Outcome != hooks.Passed || v.Votes[1].Outcome != hooks.Impossible || v.Votes[1].Says != noForm || v.Votes[2].Outcome != third {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
