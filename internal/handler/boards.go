// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// boards are the open boards of the server, one for each workspace that somebody
// uses or that has work. A board opens when it is needed and closes when
// nothing needs it any more, see closeIdle.
type boards struct {
	mu    sync.Mutex
	slots map[string]*boardSlot // by the id of the workspace

	// automation ends when the automation of all boards does. It is nil until
	// StartAutomation.
	automation context.Context
	closed     bool // the server stops, and no board opens any more

	// changed is told of every change of a task on any board, and of the settings of a
	// workspace.
	changed bell.Bell
	// settings is told when what the pages show of a workspace beside its tasks has changed, see
	// [workspaceState]. That is worked out with git, so no change of a task asks for it.
	settings bell.Bell
	// news tells that a server may have something new on the boards of a team.
	news bell.Bell
}

// boardSlot is the place of one board. While it opens or closes, those who want
// it wait at the slot and nobody waits for another board.
type boardSlot struct {
	opening sync.Mutex // guards board and gone; taken before boards.mu, or with it for a slot without uses
	board   *Board     // nil while it is closed
	gone    bool       // the slot has no place any more, and whoever waited at it asks again

	uses     int       // guarded by boards.mu: requests, streams and work in the background
	lastUsed time.Time // guarded by boards.mu
}

func newBoards() *boards {
	return &boards{
		slots: map[string]*boardSlot{},
	}
}

// boardsChanged tells the pages, and what works by itself, that there is something new on the
// boards beside a change of a task, such as a project or an event in an Inbox.
func (h *Handler) boardsChanged() { h.boards.changed.Ring() }

// settingsChanged tells the pages that they show something else of the workspaces beside their
// tasks, such as what is connected.
func (h *Handler) settingsChanged() { h.boards.settings.Ring() }

// workspaceChanged tells the pages, and what works by itself, that a workspace has other settings.
func (h *Handler) workspaceChanged() {
	h.boardsChanged()
	h.settingsChanged()
}

// watchBoards returns what is told of every change on the boards until stop is called.
func (h *Handler) watchBoards() (changed <-chan struct{}, stop func()) {
	return h.boards.changed.Watch()
}

// watchSettings returns what is told until stop is called when the pages show something else of
// the workspaces beside their tasks.
func (h *Handler) watchSettings() (changed <-chan struct{}, stop func()) {
	return h.boards.settings.Watch()
}

// openBoard returns the board of a workspace and opens it when it is not open.
// It stays open until leave is called, and longer while it has work.
//
//nolint:contextcheck // the board outlives the request that opens it
func (h *Handler) openBoard(id string) (_ *Board, leave func(), err error) {
	slot, leave, err := h.boards.enter(id)
	if err != nil {
		return nil, nil, err
	}
	slot.opening.Lock()
	defer slot.opening.Unlock()
	if slot.gone {
		leave()
		return h.openBoard(id)
	}
	if slot.board == nil {
		if slot.board, err = h.newBoard(id, slot); err != nil {
			leave()
			return nil, nil, err
		}
	}
	return slot.board, leave, nil
}

// enter opens the board of a workspace for somebody who asks for something there, until leave is
// called. The context that it returns ends when the workspace is deleted, and names the caller to
// the store, whose events and messages say who caused them.
func (h *Handler) enter(asked context.Context, id string) (_ *Board, ctx context.Context, leave func(), err error) {
	b, leaveBoard, err := h.openBoard(id)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, end := context.WithCancel(stampEventActor(asked))
	stop := context.AfterFunc(b.open, end) //nolint:contextcheck // the board ends the request, not the other way round
	return b, ctx, func() {
		stop()
		end()
		leaveBoard()
	}, nil
}

// AtWorkspace calls do with the board of a workspace, for work that no request asked for,
// such as what was planned for an event. The board is open until do returns, and longer
// for what do began in the background.
func (h *Handler) AtWorkspace(id string, do func(*Board) error) error {
	b, leave, err := h.openBoard(id)
	if err != nil {
		return fmt.Errorf("open the workspace %s: %w", id, err)
	}
	defer leave()
	return do(b)
}

// enter counts one more use of the board of a workspace, until leave is called.
func (bs *boards) enter(id string) (_ *boardSlot, leave func(), err error) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.closed {
		return nil, nil, fmt.Errorf("open the board of %s: the server stops", id)
	}
	slot, ok := bs.slots[id]
	if !ok {
		slot = &boardSlot{}
		bs.slots[id] = slot
	}
	return slot, bs.use(slot), nil
}

// use counts one more use of a slot, until leave is called. The caller holds mu.
func (bs *boards) use(slot *boardSlot) (leave func()) {
	slot.uses++
	return sync.OnceFunc(func() {
		bs.mu.Lock()
		defer bs.mu.Unlock()
		slot.uses--
		slot.lastUsed = time.Now()
	})
}

// eachBoard calls fn with every open board, one after the other.
func (h *Handler) eachBoard(fn func(*Board)) {
	type usedSlot struct {
		*boardSlot
		leave func()
	}
	h.boards.mu.Lock()
	open := make([]usedSlot, 0, len(h.boards.slots))
	for _, slot := range h.boards.slots {
		open = append(open, usedSlot{slot, h.boards.use(slot)})
	}
	h.boards.mu.Unlock()
	for _, slot := range open {
		slot.opening.Lock()
		b := slot.board
		slot.opening.Unlock()
		if b != nil {
			fn(b)
		}
		slot.leave()
	}
}

// whileOpen calls fn with the board of a workspace if that is open, and reports whether it is.
// That is no use of the board, so whoever asks again and again does not keep it open.
func (h *Handler) whileOpen(id string, fn func(*Board)) bool {
	h.boards.mu.Lock()
	slot, ok := h.boards.slots[id]
	if ok {
		slot.uses++ // it does not close under fn
	}
	h.boards.mu.Unlock()
	if !ok {
		return false
	}
	defer func() {
		h.boards.mu.Lock()
		defer h.boards.mu.Unlock()
		slot.uses--
	}()
	slot.opening.Lock()
	b := slot.board
	slot.opening.Unlock()
	if b != nil {
		fn(b)
	}
	return b != nil
}

// StartAutomation has every workspace follow its own switches and routines until
// ctx ends, also while nobody looks at it. The workspaces open in the
// background, the one used last first, and those without anything to do close
// again.
func (h *Handler) StartAutomation(ctx context.Context) {
	h.boards.mu.Lock()
	h.boards.automation = ctx
	h.boards.mu.Unlock()
	h.eachBoard((*Board).automate)
	h.background.Go("open-boards", func() { h.openAll(ctx) })
	h.background.Go("close-idle-boards", func() {
		tick := time.NewTicker(constants.BoardIdleTimeout)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				h.closeIdle(now) //nolint:contextcheck // what a board leaves behind is kept also when the server stops
			}
		}
	})
}

// openAll opens every workspace once. One whose folder is gone, such as one on a
// disk that is not connected, stays closed until somebody opens it.
func (h *Handler) openAll(ctx context.Context) {
	list, err := h.workspace.ListWorkspaces()
	if err != nil {
		logger.Handler.Error("automation: the list of workspaces cannot be read", "error", err)
		return
	}
	for _, ws := range list {
		if ws.Dormant || ctx.Err() != nil {
			continue
		}
		_, leave, err := h.openBoard(ws.ID)
		if err != nil {
			logger.Handler.Warn("the automation of a workspace does not run", "workspace", ws.ID, "error", err)
			continue
		}
		leave()
	}
}

// readSettings has the boards go by the settings file after it was changed. limit says that it has
// another limit of parallel tasks, and waiting and failing that the person wants to be told now
// of what waits for them and of branches that fail.
func (h *Handler) readSettings(limit, waiting, failing bool) {
	h.cachedMaxParallel.Invalidate()
	h.wishes.Invalidate()
	h.settingsChanged() // which has the limit

	h.eachBoard(func(b *Board) {
		if limit { // more tasks may run now, in every workspace that has no limit of its own
			b.startPasses(b.tryAutoPromote)
		}
		b.startListening(waiting, failing)
	})
}

// closeIdle closes the boards that nobody has used for a while and that have
// nothing to do.
func (h *Handler) closeIdle(now time.Time) {
	h.boards.mu.Lock()
	var idle []*boardSlot
	for id, slot := range h.boards.slots {
		if slot.uses > 0 || now.Sub(slot.lastUsed) < constants.BoardIdleTimeout {
			continue
		}
		// Nobody holds it without a use, except for the moment after the last.
		slot.opening.Lock()
		switch {
		case slot.board == nil:
			delete(h.boards.slots, id)
			slot.opening.Unlock()
		case slot.board.busy():
			slot.opening.Unlock()
		default:
			idle = append(idle, slot)
		}
	}
	h.boards.mu.Unlock()
	for _, slot := range idle {
		slot.board.leaveNeeds()
		slot.board.close()
		slot.board = nil
		slot.opening.Unlock()
	}
}

// closeBoard closes the board of a workspace that is being deleted. The requests
// about it end, and the keys of its sources are deleted, which are not among its data.
func (h *Handler) closeBoard(id string, tasks *store.Store) {
	h.boards.mu.Lock()
	slot, ok := h.boards.slots[id]
	delete(h.boards.slots, id)
	h.boards.mu.Unlock()
	if ok {
		slot.close()
	}
	h.atRest.forget(id)
	if err := h.sourcesIn(context.Background(), tasks.DataDir()).ForgetKeys(); err != nil {
		logger.Handler.Warn("the key of a source of a deleted workspace is still here", "workspace", id, "error", err)
	}
}

// close closes the board of a slot that has been taken out of its place.
func (s *boardSlot) close() {
	s.opening.Lock()
	defer s.opening.Unlock()
	s.gone = true
	if s.board != nil {
		s.board.close()
		s.board = nil
	}
}

// Close closes all boards. No board opens afterwards. It can be called more than
// once.
func (h *Handler) Close() {
	h.signIns.Close()
	h.boards.mu.Lock()
	h.boards.closed = true
	open := h.boards.slots
	h.boards.slots = map[string]*boardSlot{}
	h.boards.mu.Unlock()
	for _, slot := range open {
		slot.close()
	}
}

// StopImplementing has the automation start no more tasks in the workspace of a
// task, until somebody switches it on again, also after a restart of the server.
func (h *Handler) StopImplementing(ctx context.Context, task uuid.UUID) {
	h.eachBoard(func(b *Board) {
		if b.store.Knows(task) {
			b.SetAutoimplement(false)
			b.keepSwitches(ctx, workspace.Switches{Autoimplement: new(false)})
		}
	})
}
