// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"io"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// hooking is what the server knows of the hooks that run right now: what each prints, and how
// many commands run at the same time.
type hooking struct {
	mu    sync.Mutex
	live  map[string]*livelog.Log // by the ID of the run
	taken int
	freed chan struct{} // closed when a place is free again; nil when nobody waits
	// open are the tasks whose hooks ran when the server stopped, until they run again.
	open map[uuid.UUID]bool
}

func (h *hooking) goesOn(task uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open == nil {
		h.open = map[uuid.UUID]bool{}
	}
	h.open[task] = true
}

// takesUp reports whether the hooks of a task have to run again, and does so once.
func (h *hooking) takesUp(task uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	open := h.open[task]
	delete(h.open, task)
	return open
}

// begin returns where a run writes to while it is under way. leave ends that.
func (h *hooking) begin(run string) (live io.Writer, leave func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.live == nil {
		h.live = map[string]*livelog.Log{}
	}
	log := livelog.Tail(hooks.OutputLimit)
	h.live[run] = log
	return log, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.live, run)
		log.Close()
	}
}

// HookReader reads what a run of a hook prints. It is nil when the run is not under way.
func (r *Runner) HookReader(run string) *livelog.Reader {
	h := &r.hooking
	h.mu.Lock()
	defer h.mu.Unlock()
	if log := h.live[run]; log != nil {
		return log.NewReader()
	}
	return nil
}

// place waits until fewer than most commands of hooks run at the same time, and returns what
// gives the place back. most is asked again whenever one has ended.
func (h *hooking) place(ctx context.Context, most func() int) (giveBack func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for h.taken >= most() {
		if h.freed == nil {
			h.freed = make(chan struct{})
		}
		freed := h.freed
		h.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
		}
		h.mu.Lock()
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
	}
	h.taken++
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.taken--
		if h.freed != nil {
			close(h.freed)
			h.freed = nil
		}
	}), nil
}

// mostHooks is how many commands of hooks run at the same time, as far as it is about a task of
// a workspace.
func (r *Runner) mostHooks(home home) int {
	own := 0
	if most := r.choicesOf(home).MaxTestParallel; most != nil {
		own = *most
	}
	return max(1, cmp.Or(own, r.settings().MaxTestParallelTasks, constants.DefaultMaxTestConcurrentTasks))
}
