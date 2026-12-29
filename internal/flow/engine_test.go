// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// crew does the steps of a run as its script says, and notes what each step was given.
type crew struct {
	mu     sync.Mutex
	script map[string][]Outcome // the last one counts for all turns after it
	errs   map[string]error
	turns  map[string]int
	seen   []string
}

func (c *crew) work(_ context.Context, step Step, in Input) (Outcome, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen = append(c.seen, step.AgentSlug+in.String())
	if c.turns == nil {
		c.turns = map[string]int{}
	}
	turn := c.turns[step.AgentSlug]
	c.turns[step.AgentSlug]++
	if err := c.errs[step.AgentSlug]; err != nil {
		return Outcome{}, err
	}
	plan := c.script[step.AgentSlug]
	if len(plan) == 0 {
		return Outcome{Text: fmt.Sprintf("%s%d", step.AgentSlug, turn+1)}, nil
	}
	return plan[min(turn, len(plan)-1)], nil
}

func (in Input) String() string {
	var b strings.Builder
	for _, part := range []struct {
		name string
		of   []Answer
	}{{"<", in.Answers}, {" back:", in.Back}, {" returned:", in.Returned}} {
		for _, a := range part.of {
			fmt.Fprintf(&b, "%s%s=%s", part.name, a.Agent, a.Text)
		}
	}
	if in.Asked != nil {
		fmt.Fprintf(&b, " asked:%s=%s", in.Asked.Agent, in.Asked.Text)
	}
	for _, s := range in.HandsTo {
		b.WriteString(" >" + s.AgentSlug)
	}
	return b.String()
}

var errCrash = errors.New("crashed")

func TestExecute(t *testing.T) {
	says := func(text string) Outcome { return Outcome{Text: text} }
	sendsBack := func(text string) Outcome { return Outcome{Text: text, SendsBack: true} }
	hands := func(text string, to ...string) Outcome {
		o := Outcome{Text: text}
		for _, agent := range to {
			o.Hands = append(o.Hands, Answer{agent, "do it"})
		}
		return o
	}
	judged := []Step{{AgentSlug: "plan"}, {AgentSlug: "write"}, {AgentSlug: "judge", BackTo: "write", AtMost: 2}, {AgentSlug: "tidy"}}
	three := []Step{{AgentSlug: "lead"}, {AgentSlug: "b"}, {AgentSlug: "c"}}
	for name, tc := range map[string]struct {
		flow   Flow
		script map[string][]Outcome
		errs   map[string]error
		want   []string // what the steps got, in order
		err    error
		not    string // the judge that the work did not pass
		answer string // of the run
	}{
		"each gets the answers of all before it": {
			flow:   Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}, {AgentSlug: "c"}}},
			want:   []string{"a", "b<a=a1", "c<a=a1<b=b1"},
			answer: "c1",
		},
		"or of the one that it names": {
			flow:   Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}, {AgentSlug: "c", InputFrom: "a"}}},
			want:   []string{"a", "b<a=a1", "c<a=a1"},
			answer: "c1",
		},
		"or of none": {
			flow:   Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b", TaskOnly: true}, {AgentSlug: "c"}}},
			want:   []string{"a", "b", "c<a=a1<b=b1"},
			answer: "c1",
		},
		"no answer is not passed on": {
			flow:   Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}}},
			script: map[string][]Outcome{"a": {says("")}},
			want:   []string{"a", "b"},
			answer: "b1",
		},
		"a failure ends the run": {
			flow: Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}}},
			errs: map[string]error{"a": errCrash}, want: []string{"a"}, err: errCrash,
		},
		"unless the step is optional": {
			flow: Flow{Steps: []Step{{AgentSlug: "a", Optional: true}, {AgentSlug: "b"}}},
			errs: map[string]error{"a": errCrash}, want: []string{"a", "b"},
			answer: "b1",
		},
		"or the run was ended": {
			flow: Flow{Steps: []Step{{AgentSlug: "a", Optional: true}, {AgentSlug: "b"}}},
			errs: map[string]error{"a": fmt.Errorf("%w: stopped", ErrEnd)}, want: []string{"a"}, err: ErrEnd,
		},
		"nothing left to do": {
			flow:   Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}}},
			script: map[string][]Outcome{"a": {{Text: "answered", Over: true}}},
			want:   []string{"a"},
			answer: "answered",
		},
		"work that passes goes on": {
			flow:   Flow{Steps: judged},
			want:   []string{"plan", "write<plan=plan1", "judge<plan=plan1<write=write1", "tidy<plan=plan1<write=write1<judge=judge1"},
			answer: "tidy1",
		},
		"work that does not pass goes back": {
			flow:   Flow{Steps: judged},
			script: map[string][]Outcome{"judge": {sendsBack("no tests"), says("good")}},
			want: []string{
				"plan", "write<plan=plan1", "judge<plan=plan1<write=write1",
				"write<plan=plan1 back:judge=no tests", "judge<plan=plan1<write=write2",
				"tidy<plan=plan1<write=write2<judge=good",
			},
			answer: "tidy1",
		},
		"as often as the step may send it": {
			flow:   Flow{Steps: judged},
			script: map[string][]Outcome{"judge": {sendsBack("no")}},
			want: []string{
				"plan", "write<plan=plan1", "judge<plan=plan1<write=write1",
				"write<plan=plan1 back:judge=no", "judge<plan=plan1<write=write2",
				"write<plan=plan1 back:judge=no", "judge<plan=plan1<write=write3",
			},
			not:    "judge",
			answer: "no",
		},
		"which is three times when it says nothing": {
			flow:   Flow{Steps: []Step{{AgentSlug: "w"}, {AgentSlug: "j", BackTo: "w"}}},
			script: map[string][]Outcome{"j": {sendsBack("no")}},
			want: []string{
				"w", "j<w=w1", "w back:j=no", "j<w=w2", "w back:j=no", "j<w=w3", "w back:j=no", "j<w=w4",
			},
			not:    "j",
			answer: "no",
		},
		"the first agent hands on": {
			flow:   Flow{Dynamic: true, Steps: three},
			script: map[string][]Outcome{"lead": {hands("", "c", "b"), says("done")}},
			want:   []string{"lead >b >c", "c asked:lead=do it", "b asked:lead=do it", "lead returned:c=c1 returned:b=b1 >b >c"},
			answer: "done",
		},
		"one that fails is told of": {
			flow:   Flow{Dynamic: true, Steps: three},
			script: map[string][]Outcome{"lead": {hands("", "b"), says("done")}}, errs: map[string]error{"b": errCrash},
			want:   []string{"lead >b >c", "b asked:lead=do it", "lead returned:b=This was not done: crashed >b >c"},
			answer: "done",
		},
		"a stop is not": {
			flow:   Flow{Dynamic: true, Steps: three},
			script: map[string][]Outcome{"lead": {hands("", "b"), says("done")}}, errs: map[string]error{"b": ErrEnd},
			want: []string{"lead >b >c", "b asked:lead=do it"}, err: ErrEnd,
		},
		"every agent hands on, but not to one that waits for it": {
			flow:   Flow{Dynamic: true, Topology: TopologyMesh, Steps: three},
			script: map[string][]Outcome{"lead": {hands("", "b"), says("done")}, "b": {hands("", "c", "lead"), says("both")}},
			want: []string{
				"lead >b >c", "b asked:lead=do it >c", "c asked:b=do it",
				"b returned:c=c1 returned:lead=This was not done: no more work can be handed on in this run. >c",
				"lead returned:b=both >b >c",
			},
			answer: "done",
		},
		"not deeper than the flow says": {
			flow:   Flow{Dynamic: true, Topology: TopologyMesh, MaxHandoffDepth: 1, Steps: three},
			script: map[string][]Outcome{"lead": {hands("", "b"), says("done")}},
			want:   []string{"lead >b >c", "b asked:lead=do it", "lead returned:b=b1 >b >c"},
			answer: "done",
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := &crew{script: tc.script, errs: tc.errs}
			answer, err := Execute(t.Context(), tc.flow, c.work)
			if !slices.Equal(c.seen, tc.want) {
				t.Errorf("the steps got\n\t%s\nwant\n\t%s", strings.Join(c.seen, "\n\t"), strings.Join(tc.want, "\n\t"))
			}
			if not, is := errors.AsType[*NotPassedError](err); is != (tc.not != "") || is && not.Agent != tc.not {
				t.Errorf("error %v, want the work not to pass %q", err, tc.not)
			} else if !is && !errors.Is(err, tc.err) {
				t.Errorf("error %v, want %v", err, tc.err)
			}
			if answer != tc.answer {
				t.Errorf("the run answers %q, want %q", answer, tc.answer)
			}
		})
	}
}

// Agents that keep handing work to each other come to an end.
func TestExecute_HandsOnOnlySoOften(t *testing.T) {
	c := &crew{script: map[string][]Outcome{"lead": {{Hands: []Answer{{"b", "again"}, {"b", "and again"}}}}}}
	stop := errors.New("enough")
	turns := 0
	_, err := Execute(t.Context(), Flow{Dynamic: true, Steps: []Step{{AgentSlug: "lead"}, {AgentSlug: "b"}}}, func(ctx context.Context, step Step, in Input) (Outcome, error) {
		if step.AgentSlug == "lead" && len(in.HandsTo) == 0 {
			return Outcome{Text: "done"}, nil
		}
		if turns++; turns > 100 {
			return Outcome{}, stop
		}
		return c.work(ctx, step, in)
	})
	if err != nil || c.turns["b"] != mostHanded {
		t.Errorf("error %v after %d handovers, want %d", err, c.turns["b"], mostHanded)
	}
}

// The steps of a stage run at the same time, and the first that fails stops the others.
func TestExecute_SideBySide(t *testing.T) {
	stage := []Step{{AgentSlug: "a", RunInParallelWith: []string{"b"}}, {AgentSlug: "b"}, {AgentSlug: "c"}}
	var both sync.WaitGroup
	both.Add(2)
	var mu sync.Mutex
	after := ""
	if _, err := Execute(t.Context(), Flow{Steps: stage}, func(_ context.Context, step Step, in Input) (Outcome, error) {
		if step.AgentSlug == "c" {
			mu.Lock()
			defer mu.Unlock()
			after = in.String()
			return Outcome{}, nil
		}
		both.Done()
		both.Wait() // ends only when the other one works too
		return Outcome{Text: "ok"}, nil
	}); err != nil || after != "<a=ok<b=ok" {
		t.Errorf("error %v, and the step after them got %q", err, after)
	}

	_, err := Execute(t.Context(), Flow{Steps: stage}, func(ctx context.Context, step Step, _ Input) (Outcome, error) {
		if step.AgentSlug == "a" {
			return Outcome{}, errCrash
		}
		<-ctx.Done()
		return Outcome{}, ctx.Err()
	})
	if !errors.Is(err, errCrash) {
		t.Errorf("error %v, want that of the step that failed first", err)
	}
}

// When the work of several does not pass, it goes back to the earliest step that one names.
func TestExecute_SeveralJudges(t *testing.T) {
	for _, names := range [][2]string{{"write", "plan"}, {"plan", "write"}} {
		c := &crew{script: map[string][]Outcome{"x": {{Text: "bad", SendsBack: true}, {Text: "ok"}}, "y": {{Text: "worse", SendsBack: true}, {Text: "ok"}}}}
		_, err := Execute(t.Context(), Flow{Steps: []Step{
			{AgentSlug: "plan"}, {AgentSlug: "write"},
			{AgentSlug: "x", BackTo: names[0], RunInParallelWith: []string{"y"}}, {AgentSlug: "y", BackTo: names[1]},
		}}, c.work)
		if err != nil || !slices.Contains(c.seen, "plan back:x=bad back:y=worse") || !slices.Contains(c.seen, "write<plan=plan2") {
			t.Errorf("back to %v: error %v, the steps got %q", names, err, c.seen)
		}
	}
}

func TestExecute_NobodyWorksAfterTheEnd(t *testing.T) {
	t.Run("the server stops during an optional step", func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		_, err := Execute(ctx, Flow{Steps: []Step{{AgentSlug: "a", Optional: true}}}, func(context.Context, Step, Input) (Outcome, error) {
			stop()
			return Outcome{}, errCrash
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error %v, want that the run was stopped", err)
		}
	})
	t.Run("a step breaks down", func(t *testing.T) {
		_, err := Execute(t.Context(), Flow{Steps: []Step{{AgentSlug: "a"}}}, func(context.Context, Step, Input) (Outcome, error) { panic("oh") })
		if err == nil || !strings.Contains(err.Error(), "oh") {
			t.Errorf("error %v, want what broke", err)
		}
	})
}

// A flow that is changed while it runs is done as it was at the start.
func TestExecute_KeepsTheFlowOfItsStart(t *testing.T) {
	f := Flow{Steps: []Step{{AgentSlug: "a"}, {AgentSlug: "b"}}}
	c := &crew{}
	if _, err := Execute(t.Context(), f, func(ctx context.Context, step Step, in Input) (Outcome, error) {
		f.Steps[1].AgentSlug = "other"
		return c.work(ctx, step, in)
	}); err != nil || !slices.Equal(c.seen, []string{"a", "b<a=a1"}) {
		t.Errorf("error %v after %q", err, c.seen)
	}
}
