// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cache"

	"latere.ai/x/wallfacer/internal/constants"
)

// TestDiffCacheImmutableNeverExpires verifies that permanent entries survive
// far past the TTL (simulated 100 years), ensuring done/cancelled task diffs
// are cached indefinitely.
func TestDiffCacheImmutableNeverExpires(t *testing.T) {
	t.Parallel()
	now := time.Now()
	clock := func() time.Time { return now }
	c := &diffCache{
		c: cache.New[uuid.UUID, DiffCacheEntry](
			constants.DiffCacheTTL,
			cache.WithClock[uuid.UUID, DiffCacheEntry](clock),
			cache.WithMaxSize[uuid.UUID, DiffCacheEntry](constants.MaxImmutableDiffEntries),
		),
	}
	id := uuid.New()
	c.set(id, DiffCacheEntry{
		Diff:      TaskDiff{Diff: "immutable"},
		ETag:      "etag1",
		Immutable: true,
	})

	// Advance time 100 years.
	now = now.Add(100 * 365 * 24 * time.Hour)

	_, ok := c.get(id, time.Time{})
	if !ok {
		t.Error("immutable entry must never expire, but get() returned miss 100 years in the future")
	}
}

func TestDiffCacheInvalidateIsolation(t *testing.T) {
	t.Parallel()
	c := newDiffCache()
	id1 := uuid.New()
	id2 := uuid.New()

	c.set(id1, DiffCacheEntry{Diff: TaskDiff{Diff: "a"}, ETag: "e1", Immutable: true})
	c.set(id2, DiffCacheEntry{Diff: TaskDiff{Diff: "b"}, ETag: "e2", Immutable: true})

	c.invalidate(id1)

	if _, ok := c.get(id1, time.Time{}); ok {
		t.Error("id1 should be gone after invalidate")
	}
	if _, ok := c.get(id2, time.Time{}); !ok {
		t.Error("id2 should still be present after invalidating id1")
	}
}

// TestDiffETag verifies that diffETag is deterministic, produces 16-char output,
// and yields different tags for different diffs.
func TestDiffETag(t *testing.T) {
	t.Parallel()
	diff := TaskDiff{Diff: "test", BehindCounts: map[string]int{"a": 1, "b": 2}}

	tag1 := diffETag(diff)
	tag2 := diffETag(diff)
	if tag1 != tag2 {
		t.Errorf("diffETag is not deterministic: %q != %q", tag1, tag2)
	}

	if len(tag1) != 16 {
		t.Errorf("expected 16-char ETag, got %d chars: %q", len(tag1), tag1)
	}

	other := TaskDiff{Diff: "test", BehindCounts: map[string]int{"a": 2, "b": 1}}
	tag3 := diffETag(other)
	if tag1 == tag3 {
		t.Errorf("different diffs produced the same ETag: %q", tag1)
	}
}

// TestDiffCacheLRUEviction verifies that the cache evicts the least recently
// used immutable entry when MaxImmutableDiffEntries is exceeded.
func TestDiffCacheLRUEviction(t *testing.T) {
	t.Parallel()
	c := newDiffCache()

	ids := make([]uuid.UUID, constants.MaxImmutableDiffEntries+1)
	for i := range ids {
		ids[i] = uuid.New()
		c.set(ids[i], DiffCacheEntry{
			Diff:      TaskDiff{Diff: "data"},
			ETag:      "e",
			Immutable: true,
		})
	}

	// The oldest entry (ids[0]) must have been evicted.
	if _, ok := c.get(ids[0], time.Time{}); ok {
		t.Error("oldest entry should have been evicted but is still retrievable")
	}

	// The newest entry must still be present.
	if _, ok := c.get(ids[constants.MaxImmutableDiffEntries], time.Time{}); !ok {
		t.Error("newest entry should still be retrievable after eviction")
	}
}

func TestDiffCacheLRUResetOnDuplicateSet(t *testing.T) {
	t.Parallel()
	c := newDiffCache()
	id := uuid.New()

	c.set(id, DiffCacheEntry{Immutable: true, Diff: TaskDiff{Diff: "v1"}, ETag: "e1"})
	c.set(id, DiffCacheEntry{Immutable: true, Diff: TaskDiff{Diff: "v2"}, ETag: "e2"})

	entry, ok := c.get(id, time.Time{})
	if !ok {
		t.Fatal("entry should be retrievable")
	}
	if entry.Diff.Diff != "v2" {
		t.Errorf("expected the latest diff, got %q", entry.Diff.Diff)
	}
}

// TestDiffCacheConcurrentAccess exercises concurrent set/get/invalidate calls
// to verify there are no data races (detected by -race).
func TestDiffCacheConcurrentAccess(_ *testing.T) {
	c := newDiffCache()
	id := uuid.New()

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				c.set(id, DiffCacheEntry{
					Diff:      TaskDiff{Diff: "concurrent"},
					ETag:      "ce",
					Immutable: false,
				})
			} else {
				if i%4 == 1 {
					c.get(id, time.Time{})
				} else {
					c.invalidate(id)
				}
			}
		}()
	}

	wg.Wait()
}
