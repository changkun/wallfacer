// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// changeSize is how large the work of a task is, over all its folders.
//
//ts:export ChangeSize
type changeSize struct {
	Files   int `json:"files"`
	Added   int `json:"added"` // lines
	Removed int `json:"removed"`
}

// taskSizes has the tasks that have changed something.
//
//ts:export TaskSizes
type taskSizes struct {
	Sizes map[uuid.UUID]changeSize `json:"sizes"`
}

// ListTaskSizes answers GET …/tasks/sizes for the tasks of the board that have begun.
func (b *Board) ListTaskSizes(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.sizesOfTasks(r.Context()))
}

// sizesOfTasks counts the changes of the tasks that have begun, in the same diff that the task
// itself shows.
func (b *Board) sizesOfTasks(ctx context.Context) taskSizes {
	var mu sync.Mutex
	all := taskSizes{map[uuid.UUID]changeSize{}}
	var each errgroup.Group
	each.SetLimit(8) // each runs git
	for _, task := range b.store.ListTasks(ctx, false) {
		if len(task.WorktreePaths) == 0 {
			continue
		}
		each.Go(func() error {
			size, known := b.sizeCache.get(&task)
			if !known {
				now, patches, err := readPatches(ctx, b.store, &task)
				if err != nil {
					logger.Handler.WarnContext(ctx, "count the changes of a task", "task", task.ID, "error", err)
					return nil
				}
				size = sizeOf(patches)
				b.sizeCache.set(now, size)
			}
			if size != (changeSize{}) {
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
func sizeOf(patches []taskPatch) (size changeSize) {
	for _, p := range patches {
		inHunk := false
		for line := range strings.Lines(p.diff) {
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
	size changeSize
	at   int64 // when the task had last changed, in nanoseconds
}

func (c *sizeCache) get(t *store.Task) (changeSize, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept, ok := c.sizes[t.ID]
	return kept.size, ok && t.Status.IsFinished() && kept.at == t.UpdatedAt.UnixNano()
}

func (c *sizeCache) set(t *store.Task, size changeSize) {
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
