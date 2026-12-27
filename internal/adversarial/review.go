// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package adversarial wires wallfacer's harnesses into the topos adversarial
// debate protocol. It provides implementations of [Verifier] — the
// wallfacer-side verification interface — backed by wallfacer's runner.
//
// This package is the single wallfacer seam onto the topos adversarial engine
// (latere.ai/x/topos/adversarial and its claude proposer): it holds the engine
// implementations, so it names the engine, and the embeddable-boundary guard
// (internal/agentgraph) permits those imports only here. Every other wallfacer
// package depends on this package's own types instead.
//
// [ReviewVerifier] is the only implementation. It is constructed once at
// handler startup; the reviewEnabled runtime flag is checked per call rather
// than by swapping the implementation, and verification additionally requires
// the task to have a non-nil SessionID.
package adversarial

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync/atomic"

	toposadv "latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
)

// Supported is whether reviews run on this system. The engine syncs the folders
// it writes, which Windows refuses. A test sets it to stand in for another system.
var Supported atomic.Bool

func init() { Supported.Store(runtime.GOOS != "windows") }

// ReviewVerifier implements [Verifier] with the engine of topos. Both sides of the debate
// are agents of the runner.
type ReviewVerifier struct{ runner runner.Interface }

// NewReviewVerifier returns a verifier whose agents r runs.
func NewReviewVerifier(r runner.Interface) Verifier { return &ReviewVerifier{runner: r} }

// Critics returns which harnesses look for faults, in turns when there are several critics:
// the one that did the work, and then one of the account that takes over for it at its
// limit. Another model has other blind spots. One that may not read the work any more has its
// place taken.
func Critics(computer harness.Computer, author harness.ID) []harness.ID {
	if computer.Allows(harness.Pick{Harness: author}) != nil {
		on, _ := computer.For(harness.Choice{}, harness.Need{Turns: true}) // the review says what is missing
		author = on.Harness
	}
	critics := []harness.ID{author}
	if _, _, other, ok := computer.Relief(harness.Pick{Harness: author}, harness.Need{Turns: true}); ok {
		critics = append(critics, other.Harness)
	}
	return critics
}

// Verify runs a review of the work of a task. The result is nil when no session has done it.
func (v *ReviewVerifier) Verify(ctx context.Context, in VerifyInput) (*VerifyResult, error) {
	if in.SessionID == "" {
		return nil, nil
	}

	// Critics run in a throwaway copy of the work, not in in.Cwd (the
	// real worktree). wallfacer's claude harness runs agents with
	// --dangerously-skip-permissions, so a critic in the real tree could write
	// to it and run tests that the commit pipeline would stage. Fail the run
	// rather than fall back to the unsafe real-tree path.
	criticCwd, cleanup, err := newCriticWorktree(ctx, in.Cwd)
	if err != nil {
		return nil, fmt.Errorf("review: create critic worktree: %w", err)
	}
	defer cleanup()

	d := &debate{runner: v.runner, in: in, copied: criticCwd}
	critics := Critics(v.runner.Computer(in.Folders...), in.Author)
	engine := &toposadv.Engine{
		StateDir:  in.StateDir,
		Cwd:       in.Cwd,
		ForkCount: in.ForkCount,
		Proposer:  author{d},
		NewCritic: func(forkIdx int) toposadv.Critic {
			return critic{d, critics[(forkIdx-1)%len(critics)]}
		},
		MaxRounds:   in.MaxRounds,
		CostCap:     in.CostCapTokens,
		TaskContext: buildTaskContext(in.TaskPrompt, in.Criteria),
		DiffPatch:   in.DiffPatch,
	}

	sum, err := engine.Run(ctx)
	if err != nil {
		return nil, err
	}
	return &VerifyResult{
		Stopped:    stopReason(sum.Termination),
		Unresolved: sum.Unresolved,
		Headline:   sum.Headline,
		SessionDir: sum.SessionDir,
		USD:        sum.USD,
		Unbudgeted: d.cache,
	}, nil
}

// stopReason returns why the engine ended the run early, or "" when the critics
// had nothing more to say or the agreed rounds were over.
func stopReason(termination string) StopReason {
	switch termination {
	case "steady-state", "max-turn":
		return ""
	default:
		return StopReason(termination)
	}
}

// buildTaskContext combines the task prompt and acceptance criteria into
// the TaskContext field review critics see.
func buildTaskContext(prompt, criteria string) string {
	if criteria == "" {
		return prompt
	}
	return strings.Join([]string{prompt, "## Acceptance Criteria", criteria}, "\n\n")
}
