// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"time"

	"latere.ai/x/pkg/cache"
)

// commitsBehindResult is how many commits a worktree was behind its target.
type commitsBehindResult struct {
	n   int
	err error
}

// commitsBehindCache is a short-lived in-memory cache for runner.Behind, shared
// across the three autoimplement watchers that poll waiting tasks:
// checkAndSyncWaitingTasks, tryAutoTest, and tryAutoSubmit. Each count runs up
// to 6 git subprocesses, so deduplication within a polling window
// substantially reduces subprocess overhead when N waiting tasks exist.
type commitsBehindCache struct {
	c *cache.TTLCache[string, commitsBehindResult]
}

func newCommitsBehindCache(ttl time.Duration) *commitsBehindCache {
	return &commitsBehindCache{
		c: cache.New[string, commitsBehindResult](ttl),
	}
}

// key builds a cache lookup key by joining repo and worktree paths with a
// NUL separator. NUL cannot appear in filesystem paths on any supported OS,
// making the composite key collision-free without escaping.
func (c *commitsBehindCache) key(repoPath, worktreePath string) string {
	return repoPath + "\x00" + worktreePath
}

// get returns a cached result if one exists and has not expired.
func (c *commitsBehindCache) get(repoPath, worktreePath string) (int, bool, error) {
	r, ok := c.c.Get(c.key(repoPath, worktreePath))
	if !ok {
		return 0, false, nil
	}
	return r.n, true, r.err
}

// set stores a result in the cache with the configured TTL.
func (c *commitsBehindCache) set(repoPath, worktreePath string, n int, err error) {
	c.c.Set(c.key(repoPath, worktreePath), commitsBehindResult{n: n, err: err})
}

// cached returns the result of an earlier count, or that of count.
func (c *commitsBehindCache) cached(repoPath, worktreePath string, count func() (int, error)) (int, error) {
	if n, ok, err := c.get(repoPath, worktreePath); ok {
		return n, err
	}
	return count()
}

// invalidate removes a single entry from the cache. It is a no-op when the
// entry does not exist. Call this after sync or rebase operations that change
// a worktree's HEAD so subsequent calls observe the new state.
func (c *commitsBehindCache) invalidate(repoPath, worktreePath string) {
	c.c.Invalidate(c.key(repoPath, worktreePath))
}
