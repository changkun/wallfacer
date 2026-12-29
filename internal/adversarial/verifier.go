// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"

	"latere.ai/x/wallfacer/internal/harness"
)

// Verifier is the Wallfacer-side post-run verification interface. The handler
// holds one and calls it after a task finishes; [ReviewVerifier] is the only
// implementation. The type is declared here rather than aliased onto the topos
// engine's Verifier so that the engine's integration surface stays confined to
// this package: a field added or renamed on the engine's own VerifyInput is a
// change to [ReviewVerifier.Verify] only, not to every caller.
type Verifier interface {
	// Verify runs verification on a completed task's implementation. A nil
	// result with a nil error means verification was skipped.
	Verify(ctx context.Context, in VerifyInput) (*VerifyResult, error)
}

// VerifyInput parameterizes one [Verifier.Verify] call.
type VerifyInput struct {
	TaskPrompt    string     // task description or intent
	Criteria      string     // acceptance criteria; empty means no bar
	Author        harness.ID // did the work
	Model         string     // that the author did it with
	SessionID     string     // in which it did
	DiffPatch     string     // pre-computed git diff
	Folders       []string   // those whose work it is
	Cwd           string     // working directory
	StateDir      string     // where sessions/<id>/ is written
	ForkCount     int        // number of critic forks
	MaxRounds     int        // debate rounds per fork; zero uses the engine default
	CostCapTokens int        // soft token budget; zero means unbounded
}

// VerifyResult is returned by a successful [Verifier.Verify] call.
type VerifyResult struct {
	// Stopped says why the run ended before the critics were done. It is empty
	// for a run that finished; only then does Unresolved == 0 mean that they
	// found nothing.
	Stopped    StopReason
	Unresolved int    // attacks that stand at run end
	Headline   string // markdown claim of highest-contention unresolved attack
	SessionDir string // absolute path to the session folder
	USD        float64
	// Unbudgeted is what the author of the work used of the cache. The records
	// of the session do not have it.
	Unbudgeted CacheTokens
}

// CacheTokens are tokens that an agent read from the cache or wrote into it.
type CacheTokens struct{ Read, Creation int }

// StopReason is why a review ended before the critics were done.
type StopReason string

const (
	// StoppedByCostCap means that the token budget was used up.
	StoppedByCostCap StopReason = "cost-cap"
	// StoppedByBadOutput means that a critic did not answer in the form the
	// protocol asks for, so that its reply says nothing about the work.
	StoppedByBadOutput StopReason = "malformed-output"
	// StoppedByInterrupt means that the run was cancelled.
	StoppedByInterrupt StopReason = "interrupted"
)
