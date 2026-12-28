// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/constants"
)

func TestCommitsBehindCache_InvalidateIsolation(t *testing.T) {
	t.Parallel()
	c := newCommitsBehindCache(constants.CommitsBehindCacheTTL)
	c.set("repo", "wt1", 1, nil)
	c.set("repo", "wt2", 2, nil)

	c.invalidate("repo", "wt1")

	if _, ok, _ := c.get("repo", "wt1"); ok {
		t.Error("wt1 should be gone after invalidate")
	}
	if _, ok, _ := c.get("repo", "wt2"); !ok {
		t.Error("wt2 should still be present after invalidating wt1")
	}
}

func TestCommitsBehindCache_CachesError(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("git error")
	c := newCommitsBehindCache(constants.CommitsBehindCacheTTL)
	c.set("repo", "worktree", 0, sentinel)

	_, ok, err := c.get("repo", "worktree")
	if !ok {
		t.Fatal("expected cache hit for error result, got miss")
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("expected sentinel error, got %v", err)
	}
}

func TestCommitsBehindCache_ConcurrentSafe(_ *testing.T) {
	c := newCommitsBehindCache(constants.CommitsBehindCacheTTL)
	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func() {
			defer wg.Done()
			switch i % 3 {
			case 0:
				c.set("repo", "worktree", i, nil)
			case 1:
				_, _, _ = c.get("repo", "worktree")
			case 2:
				c.invalidate("repo", "worktree")
			}
		}()
	}

	wg.Wait()
}

func TestCommitsBehindCache_KeySeparation(t *testing.T) {
	t.Parallel()
	c := newCommitsBehindCache(constants.CommitsBehindCacheTTL)
	c.set("/repo", "/wt1", 1, nil)
	c.set("/repo", "/wt2", 2, nil)

	n1, ok1, _ := c.get("/repo", "/wt1")
	n2, ok2, _ := c.get("/repo", "/wt2")

	if !ok1 || n1 != 1 {
		t.Errorf("wt1: expected (1, true), got (%d, %v)", n1, ok1)
	}
	if !ok2 || n2 != 2 {
		t.Errorf("wt2: expected (2, true), got (%d, %v)", n2, ok2)
	}
}
