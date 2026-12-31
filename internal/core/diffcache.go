// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cache"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/store"
)

// DiffCacheEntry is the diff of a task with what a browser is told to keep it by.
type DiffCacheEntry struct {
	Diff      TaskDiff
	ETag      string
	Immutable bool // true for done/cancelled/archived tasks
	// taskAt is when the task had last changed. Once an agent has gone on with
	// it, the task is a later one, and the entry is of no use any more.
	taskAt time.Time
}

// diffCache is a task-state-keyed in-memory cache for diff responses.
// Non-terminal tasks are cached for constants.DiffCacheTTL; terminal tasks are cached
// indefinitely (immutable) up to constants.MaxImmutableDiffEntries, with oldest-first eviction.
type diffCache struct {
	c *cache.TTLCache[uuid.UUID, DiffCacheEntry]
}

// newDiffCache creates a diffCache with production default options.
func newDiffCache() *diffCache {
	return &diffCache{c: cache.New(constants.DiffCacheTTL,
		cache.WithMaxSize[uuid.UUID, DiffCacheEntry](constants.MaxImmutableDiffEntries))}
}

// get returns the entry for id if there is one of the task as it is, last
// changed at taskAt, that has not expired.
func (d *diffCache) get(id uuid.UUID, taskAt time.Time) (DiffCacheEntry, bool) {
	entry, ok := d.c.Get(id)
	return entry, ok && entry.taskAt.Equal(taskAt)
}

// set stores an entry in the cache. Immutable entries are stored permanently
// with bounded eviction; volatile entries use the default TTL.
func (d *diffCache) set(id uuid.UUID, entry DiffCacheEntry) {
	if entry.Immutable {
		d.c.SetPermanent(id, entry)
	} else {
		d.c.Set(id, entry)
	}
}

// invalidate removes any cached entry for the given task.
func (d *diffCache) invalidate(id uuid.UUID) {
	d.c.Invalidate(id)
}

// diffETag returns a short name for what a diff says.
func diffETag(d TaskDiff) string {
	h := sha256.New()
	_, _ = fmt.Fprint(h, d.Diff, d.BehindCounts) // a hash takes everything, and fmt sorts a map
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// newDiffCacheEntry returns the diff of a task as it is.
func newDiffCacheEntry(diff TaskDiff, of *store.Task) DiffCacheEntry {
	return DiffCacheEntry{
		Diff: diff, ETag: diffETag(diff), taskAt: of.UpdatedAt,
		Immutable: of.Status.IsFinished() || of.Archived,
	}
}
