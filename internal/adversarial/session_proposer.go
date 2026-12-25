// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"context"
	"sync"

	toposadv "latere.ai/x/topos/adversarial"
	reviewClaude "latere.ai/x/topos/adversarial/claude"
)

// NewSessionProposer returns a Proposer backed by the claude fork-session path.
// sessionID is Task.SessionID; cwd is the task's working directory.
// Returns nil if sessionID is empty — callers must check.
//
// The proposer runs in the task's real worktree (fork-session is cwd-scoped, so
// it cannot run elsewhere) and is restricted to read-only tools:
// it can read the code to rebut and concede but cannot edit the tree wallfacer's
// commit pipeline would then stage. This is an explicit guarantee on top of
// claude's headless default-deny.
func NewSessionProposer(sessionID, cwd string) toposadv.Proposer {
	if sessionID == "" {
		return nil
	}
	return reviewClaude.NewProposer(sessionID, cwd, reviewClaude.WithProposerReadOnly())
}

// newTokensOnly keeps the cache tokens of a proposer out of what the engine
// counts. The engine adds them to the token budget for the proposer and not for
// a critic, and a proposer reads its whole session from the cache in each round.
type newTokensOnly struct {
	toposadv.Proposer

	mu    sync.Mutex
	cache CacheTokens
}

// FirstRound implements [toposadv.Proposer].
func (p *newTokensOnly) FirstRound(ctx context.Context, pointer string) (*toposadv.ProposerResult, error) {
	return p.withoutCache(p.Proposer.FirstRound(ctx, pointer))
}

// NextRound implements [toposadv.Proposer].
func (p *newTokensOnly) NextRound(ctx context.Context, forkID, pointer string) (*toposadv.ProposerResult, error) {
	return p.withoutCache(p.Proposer.NextRound(ctx, forkID, pointer))
}

func (p *newTokensOnly) withoutCache(res *toposadv.ProposerResult, err error) (*toposadv.ProposerResult, error) {
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cache.Read += res.Usage.CacheRead
	p.cache.Creation += res.Usage.CacheCreate
	res.Usage.CacheRead, res.Usage.CacheCreate = 0, 0
	return res, nil
}
