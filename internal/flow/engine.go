// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"golang.org/x/sync/errgroup"
)

// Work does one step of a run: it has the agent of the step work until it has come to an
// answer. The steps of a stage are done at the same time.
type Work func(ctx context.Context, step Step, in Input) (Outcome, error)

// Input is what a step starts from, beside the task.
type Input struct {
	// Answers are those of the steps before it, in the order of the flow.
	Answers []Answer
	// Back is what those have said who judged the work and sent it back to this step.
	Back []Answer
	// Asked is the work that another agent hands on to this one, if one does.
	Asked *Answer
	// Returned are the answers of the agents that this one has handed work to.
	Returned []Answer
	// HandsTo are the steps whose agents this one can hand work to.
	HandsTo []Step
}

// Answer is something that the agent of a step has said.
type Answer struct{ Agent, Text string }

// Outcome is what a step has come to.
type Outcome struct {
	Text string
	// SendsBack says that the step has judged the work and that it does not pass, see
	// [Step.BackTo].
	SendsBack bool
	// Hands is work for others, with the agent that it is for. Their answers start the
	// next turn of this step.
	Hands []Answer
	// Over says that there is nothing left to do for the steps after this one.
	Over bool
}

// ErrEnd is in an error that ends a run also when the step is optional.
var ErrEnd = errors.New("the run ends here")

// NotPassedError is returned when a step has sent the work back as often as it may, and it
// still does not pass.
type NotPassedError struct{ Agent string }

func (e *NotPassedError) Error() string { return fmt.Sprintf("the work does not pass %q", e.Agent) }

const (
	// usualRounds is how often a step sends work back when the flow does not say it.
	usualRounds = 3
	// usualDepth is how deep work is handed on when the flow does not say it.
	usualDepth = 3
	// mostHanded is how often work is handed on in one run, so that agents that keep
	// asking each other come to an end.
	mostHanded = 20
)

// Execute runs a flow. Its steps are done in their order. Those that name each other in
// RunInParallelWith are one stage: they are done at the same time, and the first error stops
// the others. A step that fails ends the run, unless it is optional.
//
// In a dynamic flow only the first step is done by itself; the others get what an agent hands
// to them, one after the other.
//
// The answer is that of the last step that has one, in the order of the flow. There is one
// also when the run ends with an error after a step has ended.
func Execute(ctx context.Context, f Flow, do Work) (answer string, err error) {
	r := &run{flow: cloneFlow(f), do: do, answers: map[string]string{}, sent: map[string]int{}}
	if r.flow.Dynamic && len(r.flow.Steps) > 0 {
		outcome, err := r.work(ctx, r.flow.Steps[0], Input{}, nil)
		return outcome.Text, err
	}
	err = r.inOrder(ctx)
	for _, step := range r.flow.Steps {
		answer = cmp.Or(r.answers[step.AgentSlug], answer)
	}
	return answer, err
}

type run struct {
	flow    Flow
	do      Work
	answers map[string]string // the last one of each step, by agent
	sent    map[string]int    // how often each step has sent the work back
	handed  int               // how often work was handed on
}

func (r *run) inOrder(ctx context.Context) error {
	all := stages(r.flow.Steps)
	var back []Answer
	for at := 0; at < len(all); {
		outcomes, err := r.stage(ctx, all[at], back)
		if err != nil {
			return err
		}
		back = nil
		next, over := at+1, false
		for i, step := range all[at] {
			o := outcomes[i]
			r.answers[step.AgentSlug] = o.Text
			over = over || o.Over
			if !o.SendsBack || step.BackTo == "" {
				continue
			}
			if r.sent[step.AgentSlug]++; r.sent[step.AgentSlug] > step.rounds() {
				return &NotPassedError{Agent: step.AgentSlug}
			}
			back = append(back, Answer{step.AgentSlug, o.Text})
			next = min(next, stageOf(all, step.BackTo))
		}
		if over {
			return nil
		}
		if len(back) > 0 {
			for _, stage := range all[next:] {
				for _, step := range stage {
					delete(r.answers, step.AgentSlug) // it was about work that is done again
				}
			}
		}
		at = next
	}
	return nil
}

// stage does the steps of a stage at the same time.
func (r *run) stage(ctx context.Context, stage []Step, back []Answer) ([]Outcome, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	outcomes := make([]Outcome, len(stage))
	g, stageCtx := errgroup.WithContext(ctx)
	for i, step := range stage {
		in := Input{Answers: r.before(step), Back: back}
		g.Go(func() (failed error) {
			outcome, err := r.safely(stageCtx, step, in)
			if err != nil && step.Optional && !errors.Is(err, ErrEnd) {
				slog.Warn("an optional step of a flow failed", "flow", r.flow.Slug, "step", step.AgentSlug, "error", err)
				return nil
			}
			outcomes[i] = outcome
			return err
		})
	}
	// An optional step may have failed because the server stops.
	return outcomes, cmp.Or(g.Wait(), ctx.Err())
}

// before returns what a step gets of those before it: all that they have answered, or the
// answer of the one that it names, unless it gets the task alone.
func (r *run) before(step Step) []Answer {
	if step.TaskOnly {
		return nil
	}
	var out []Answer
	for _, s := range r.flow.Steps {
		if text := r.answers[s.AgentSlug]; text != "" && s.AgentSlug != step.AgentSlug && (step.InputFrom == "" || step.InputFrom == s.AgentSlug) {
			out = append(out, Answer{s.AgentSlug, text})
		}
	}
	return out
}

// work has an agent do a step and those that it hands work to. The agents in waiting are the
// ones whose answer depends on this step, so they get nothing until it has ended.
func (r *run) work(ctx context.Context, step Step, in Input, waiting []string) (Outcome, error) {
	waiting = append(slices.Clone(waiting), step.AgentSlug)
	for {
		if in.HandsTo = nil; r.handed < mostHanded && r.handsOn(len(waiting)-1) {
			in.HandsTo = slices.DeleteFunc(slices.Clone(r.flow.Steps), func(s Step) bool { return slices.Contains(waiting, s.AgentSlug) })
		}
		outcome, err := r.safely(ctx, step, in)
		if err != nil || len(outcome.Hands) == 0 {
			return outcome, err
		}
		may := in.HandsTo
		in = Input{}
		for _, h := range outcome.Hands {
			text, err := r.handOver(ctx, may, h, step.AgentSlug, waiting)
			if err != nil {
				return outcome, err
			}
			in.Returned = append(in.Returned, Answer{h.Agent, text})
		}
	}
}

// handOver has another agent do what one hands to it. When it fails, the one that waits
// learns why and decides what to do about it.
func (r *run) handOver(ctx context.Context, may []Step, h Answer, from string, waiting []string) (string, error) {
	i := slices.IndexFunc(may, func(s Step) bool { return s.AgentSlug == h.Agent })
	if i < 0 || r.handed >= mostHanded {
		return "This was not done: no more work can be handed on in this run.", nil
	}
	r.handed++
	outcome, err := r.work(ctx, may[i], Input{Asked: &Answer{from, h.Text}}, waiting)
	switch {
	case errors.Is(err, ErrEnd):
		return "", err
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil:
		return "This was not done: " + err.Error(), nil //nolint:nilerr // the agent that waits is told
	}
	return outcome.Text, nil
}

// handsOn reports whether an agent can hand on work that others have handed on depth times
// before.
func (r *run) handsOn(depth int) bool {
	if r.flow.Topology != TopologyMesh {
		return depth == 0
	}
	return depth < cmp.Or(r.flow.MaxHandoffDepth, usualDepth)
}

// safely does a step. Nobody above can recover from a panic in a goroutine of a stage.
func (r *run) safely(ctx context.Context, step Step, in Input) (_ Outcome, failed error) {
	defer func() {
		if p := recover(); p != nil {
			failed = fmt.Errorf("the step of %q broke down: %v", step.AgentSlug, p)
		}
	}()
	return r.do(ctx, step, in)
}

func (s Step) rounds() int { return cmp.Or(s.AtMost, usualRounds) }

func stageOf(all [][]Step, agent string) int {
	return slices.IndexFunc(all, func(stage []Step) bool {
		return slices.ContainsFunc(stage, func(s Step) bool { return s.AgentSlug == agent })
	})
}

// stages puts the steps into groups that are done at the same time: each step with those that
// it names in RunInParallelWith, and with those that they name. The groups are in the order
// of their first steps.
func stages(steps []Step) [][]Step {
	if len(steps) == 0 {
		return nil
	}

	indexBySlug := make(map[string]int, len(steps))
	for i, s := range steps {
		indexBySlug[s.AgentSlug] = i
	}

	// Build adjacency via RunInParallelWith. The relation is symmetric ("these
	// run together"), so an edge declared on one side links both — otherwise a
	// step that lists an earlier-indexed peer that does not list it back would
	// be silently grouped separately and run sequentially. Unknown siblings are
	// dropped silently — the launcher surfaces them as a dispatch error if
	// they're actually referenced.
	adj := make([][]int, len(steps))
	for i, s := range steps {
		for _, peer := range s.RunInParallelWith {
			if j, ok := indexBySlug[peer]; ok && j != i {
				adj[i] = append(adj[i], j)
				adj[j] = append(adj[j], i)
			}
		}
	}

	assigned := make([]int, len(steps))
	for i := range assigned {
		assigned[i] = -1
	}
	var groups [][]Step
	for i := range steps {
		if assigned[i] != -1 {
			continue
		}
		// BFS closure of i over adj.
		groupID := len(groups)
		queue := []int{i}
		assigned[i] = groupID
		members := []int{i}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, n := range adj[cur] {
				if assigned[n] == -1 {
					assigned[n] = groupID
					members = append(members, n)
					queue = append(queue, n)
				}
			}
		}
		// Keep authored order within the group.
		slices.Sort(members)
		group := make([]Step, len(members))
		for k, idx := range members {
			group[k] = steps[idx]
		}
		groups = append(groups, group)
	}
	return groups
}
