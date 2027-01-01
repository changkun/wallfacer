// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// ChangeSize is how large the work of a task is, over all its folders.
//
//ts:export ChangeSize
type ChangeSize struct {
	Files   int `json:"files"`
	Added   int `json:"added"` // lines
	Removed int `json:"removed"`
}

// TaskSizes has the tasks that have changed something.
//
//ts:export TaskSizes
type TaskSizes struct {
	Sizes map[uuid.UUID]ChangeSize `json:"sizes"`
}

// SizesOfTasks counts the changes of the tasks that have begun, in the same diff that the task
// itself shows.
func (b *Board) SizesOfTasks(ctx context.Context) TaskSizes {
	var mu sync.Mutex
	all := TaskSizes{map[uuid.UUID]ChangeSize{}}
	var each errgroup.Group
	each.SetLimit(8) // each runs git
	for _, task := range b.Store.ListTasks(ctx, false) {
		if len(task.WorktreePaths) == 0 {
			continue
		}
		each.Go(func() error {
			size, known := b.sizeCache.get(&task)
			if !known {
				now, patches, err := b.readPatches(ctx, &task)
				if err != nil {
					if !errors.Is(ctx.Err(), context.Canceled) { // and else the page that asked has gone
						logger.Core.WarnContext(ctx, "count the changes of a task", "task", task.ID, "error", err)
					}
					return nil
				}
				size = sizeOf(patches)
				b.sizeCache.set(now, size)
			}
			if size != (ChangeSize{}) {
				mu.Lock()
				all.Sizes[task.ID] = size
				mu.Unlock()
			}
			return nil
		})
	}
	_ = each.Wait() // none returns an error
	return all
}

// sizeOf counts the lines of patches as git writes them. The lines before the first hunk of
// a file name it and are no change.
func sizeOf(patches []place.Patch) (size ChangeSize) {
	for _, p := range patches {
		inHunk := false
		for line := range strings.Lines(p.Diff) {
			switch {
			case strings.HasPrefix(line, "diff --git "):
				inHunk = false
				size.Files++
			case strings.HasPrefix(line, "@@ "):
				inHunk = true
			case inHunk && line[0] == '+':
				size.Added++
			case inHunk && line[0] == '-':
				size.Removed++
			}
		}
	}
	return size
}

// sizeCache keeps the sizes of finished tasks. Their work changes only together with the
// task; that of any other changes with every file.
type sizeCache struct {
	mu    sync.Mutex
	sizes map[uuid.UUID]keptSize
}

type keptSize struct {
	size ChangeSize
	at   int64 // when the task had last changed, in nanoseconds
}

func (c *sizeCache) get(t *store.Task) (ChangeSize, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept, ok := c.sizes[t.ID]
	return kept.size, ok && t.Status.IsFinished() && kept.at == t.UpdatedAt.UnixNano()
}

func (c *sizeCache) set(t *store.Task, size ChangeSize) {
	if !t.Status.IsFinished() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sizes == nil {
		c.sizes = map[uuid.UUID]keptSize{}
	}
	c.sizes[t.ID] = keptSize{size, t.UpdatedAt.UnixNano()}
}
