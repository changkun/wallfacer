// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cache"

	"latere.ai/x/wallfacer/internal/constants"
)

// diffCacheEntry holds a pre-serialized diff response with cache metadata.
type diffCacheEntry struct {
	payload   []byte // pre-serialized JSON response
	etag      string // hex of sha256(payload)[:16]
	immutable bool   // true for done/cancelled/archived tasks
	// taskAt is when the task had last changed. Once an agent has gone on with
	// it, the task is a later one, and the entry is of no use any more.
	taskAt time.Time
}

// diffCache is a task-state-keyed in-memory cache for diff responses.
// Non-terminal tasks are cached for constants.DiffCacheTTL; terminal tasks are cached
// indefinitely (immutable) up to constants.MaxImmutableDiffEntries, with oldest-first eviction.
type diffCache struct {
	c *cache.TTLCache[uuid.UUID, diffCacheEntry]
}

// newDiffCache creates a diffCache with production default options.
func newDiffCache() *diffCache {
	return newDiffCacheWithOpts()
}

// newDiffCacheWithOpts creates a diffCache with the given additional options
// (used by tests to override eviction limits).
func newDiffCacheWithOpts(opts ...cache.Option[uuid.UUID, diffCacheEntry]) *diffCache {
	allOpts := []cache.Option[uuid.UUID, diffCacheEntry]{
		cache.WithMaxSize[uuid.UUID, diffCacheEntry](constants.MaxImmutableDiffEntries),
	}
	allOpts = append(allOpts, opts...)
	return &diffCache{
		c: cache.New[uuid.UUID, diffCacheEntry](constants.DiffCacheTTL, allOpts...),
	}
}

// get returns the entry for id if there is one of the task as it is, last
// changed at taskAt, that has not expired.
func (d *diffCache) get(id uuid.UUID, taskAt time.Time) (diffCacheEntry, bool) {
	entry, ok := d.c.Get(id)
	return entry, ok && entry.taskAt.Equal(taskAt)
}

// set stores an entry in the cache. Immutable entries are stored permanently
// with bounded eviction; volatile entries use the default TTL.
func (d *diffCache) set(id uuid.UUID, entry diffCacheEntry) {
	if entry.immutable {
		d.c.SetPermanent(id, entry)
	} else {
		d.c.Set(id, entry)
	}
}

// invalidate removes any cached entry for the given task.
func (d *diffCache) invalidate(id uuid.UUID) {
	d.c.Invalidate(id)
}

// diffETag computes a short ETag string for a diff payload.
func diffETag(payload []byte) string {
	h := sha256.Sum256(payload)
	return hex.EncodeToString(h[:])[:16]
}
