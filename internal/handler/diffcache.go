// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cache"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// diffCacheEntry is the diff of a task with what a browser is told to keep it by.
type diffCacheEntry struct {
	diff      taskDiff
	etag      string
	immutable bool // true for done/cancelled/archived tasks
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

// diffETag returns a short name for what a diff says.
func diffETag(d taskDiff) string {
	h := sha256.New()
	_, _ = fmt.Fprint(h, d.Diff, d.BehindCounts) // a hash takes everything, and fmt sorts a map
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// newDiffCacheEntry returns the diff of a task as it is.
func newDiffCacheEntry(diff taskDiff, of *store.Task) diffCacheEntry {
	return diffCacheEntry{
		diff: diff, etag: diffETag(diff), taskAt: of.UpdatedAt,
		immutable: of.Status.IsFinished() || of.Archived,
	}
}

// answerDiff sends the diff, or only that the browser has it already. A browser keeps that of a
// task that has ended for good. That of any other one it asks for each time: a sync changes
// how far the task is behind.
func answerDiff(w http.ResponseWriter, r *http.Request, e diffCacheEntry) {
	w.Header().Set("ETag", `"`+e.etag+`"`)
	if e.immutable {
		w.Header().Set("Cache-Control", "immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if r.Header.Get("If-None-Match") == `"`+e.etag+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	reply.JSON(w, http.StatusOK, e.diff)
}
