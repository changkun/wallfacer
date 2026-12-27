// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"

	"golang.org/x/sync/errgroup"
)

// Crew does the work of one run of a flow.
type Crew interface {
	// RunStep runs the agent of a step on prompt and returns its answer. The
	// steps of a stage run at the same time.
	RunStep(ctx context.Context, step Step, prompt string) (answer string, err error)
	// StageDone is called when every step of a stage has ended and none that is
	// mandatory failed. An error ends the run.
	StageDone() error
}

// Execute runs the steps of f in declared order. Those that name each other in
// RunInParallelWith are one stage: they run at the same time, and the first
// error stops the others.
//
// A step gets the answer of the step in InputFrom as its prompt. Without one,
// or when that step gave no answer, it gets prompt. A step that fails ends the
// run, unless it is optional.
func Execute(ctx context.Context, f Flow, prompt string, crew Crew) error {
	answers := map[string]string{}
	for _, stage := range stages(cloneFlow(f).Steps) {
		if err := ctx.Err(); err != nil {
			return err
		}
		given := make([]string, len(stage))
		g, stageCtx := errgroup.WithContext(ctx)
		for i, step := range stage {
			input := cmp.Or(answers[step.InputFrom], prompt)
			g.Go(func() (failed error) {
				// Nobody above can recover from a panic in this goroutine.
				defer func() {
					if p := recover(); p != nil {
						failed = fmt.Errorf("flow step %q broke down: %v", step.AgentSlug, p)
					}
				}()
				answer, err := crew.RunStep(stageCtx, step, input)
				switch {
				case err == nil:
					given[i] = answer
				case step.Optional:
					slog.Warn("an optional step of a flow failed", "flow", f.Slug, "step", step.AgentSlug, "error", err)
				default:
					return fmt.Errorf("flow step %q: %w", step.AgentSlug, err)
				}
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			return err
		}
		// An optional step may have failed because the server stops.
		if err := ctx.Err(); err != nil {
			return err
		}
		for i, step := range stage {
			answers[step.AgentSlug] = given[i]
		}
		if err := crew.StageDone(); err != nil {
			return err
		}
	}
	return nil
}

// stages walks steps in declared order and merges each
// step into the same group as any sibling it lists in
// RunInParallelWith — transitively. The three-way mutual-reference
// shape used by the "implement" flow's terminal triple
// (commit-msg/title/oversight each listing the other two) collapses
// to a single group because of the transitive closure.
//
// The returned groups preserve the appearance order of each group's
// first member so sequential flows keep their authored order.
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
