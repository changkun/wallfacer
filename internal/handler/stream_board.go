// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"strconv"
	"strings"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/store"
)

// board is the workspace that is open, with its tasks.
type board struct {
	workspaceID string // empty when none is open
	key         string // of the workspace's data
	store       *store.Store
}

func (h *Handler) currentBoard() board {
	if h.workspace != nil {
		snap := h.workspace.Snapshot()
		return board{workspaceID: snap.WorkspaceID, key: snap.Key, store: snap.Store}
	}
	s, _ := h.currentStore()
	return board{key: h.activeDataKey(), store: s}
}

// eventID names a change of the board's tasks. The numbers of a store start
// again whenever it is opened, so the id also says which workspace and which
// opening the number belongs to.
func (b board) eventID(seq int64) string {
	return b.key + ":" + b.store.OpenID() + ":" + strconv.FormatInt(seq, 10)
}

// missed returns what has changed since the event with the given id, and false
// when that cannot be told.
func (b board) missed(eventID string) ([]pubsub.Sequenced[store.TaskDelta], bool) {
	place := strings.LastIndex(eventID, ":")
	if place < 0 {
		return nil, false
	}
	seq, err := strconv.ParseInt(eventID[place+1:], 10, 64)
	if err != nil || b.eventID(seq) != eventID {
		return nil, false
	}
	deltas, tooOld := b.store.DeltasSince(seq)
	return deltas, !tooOld
}

// boardStream sends one client the tasks of the board that is open.
type boardStream struct {
	out             *sse.Writer
	h               *Handler
	viewer          *store.Principal // who sees the tasks; nil for all of them
	includeArchived bool

	board        board
	changes      <-chan pubsub.Sequenced[store.TaskDelta] // nil while no board is open
	subscription int
	sent         int64 // number of the last change the client knows
}

// resume starts the stream for a client that may have received events before.
func (s *boardStream) resume(ctx context.Context, b board, lastEventID string) error {
	key, _, _ := strings.Cut(lastEventID, ":")
	if lastEventID != "" && key != b.key {
		return s.switchTo(ctx, b)
	}
	return s.follow(ctx, b, lastEventID)
}

// switchTo tells the client that another workspace is open, and goes on with
// that one.
func (s *boardStream) switchTo(ctx context.Context, b board) error {
	data, err := json.Marshal(map[string]string{"id": b.workspaceID}, jsonopt.Write)
	if err != nil {
		return err
	}
	// The id holds no number, so a client that is cut off here gets a snapshot.
	if err := s.out.EventID(b.key+":", "workspace", data); err != nil {
		return err
	}
	return s.follow(ctx, b, "")
}

// follow leaves the board the stream was on and brings the client up to date
// with b: by the changes since the event it received last, or else by a
// snapshot.
func (s *boardStream) follow(ctx context.Context, b board, lastEventID string) error {
	s.leave()
	s.board = b
	if b.store != nil {
		// Before the tasks are read, so that no change falls in between.
		s.subscription, s.changes = b.store.Subscribe()
		if missed, ok := b.missed(lastEventID); ok {
			for _, delta := range missed {
				if err := s.send(delta); err != nil {
					return err
				}
			}
		} else if err := s.sendSnapshot(ctx); err != nil {
			return err
		}
	}
	return s.sendCounts(ctx)
}

func (s *boardStream) leave() {
	if s.changes != nil {
		s.board.store.Unsubscribe(s.subscription)
		s.changes = nil
	}
}

func (s *boardStream) sendSnapshot(ctx context.Context) error {
	tasks, seq, err := s.board.store.ListTasksAndSeq(ctx, s.viewer, s.includeArchived)
	if err != nil {
		return err
	}
	data, err := json.Marshal(tasks, jsonopt.Write)
	if err != nil {
		return err
	}
	s.sent = seq
	return s.out.EventID(s.board.eventID(seq), "snapshot", data)
}

// change passes on a change unless the client knows it already.
func (s *boardStream) change(ctx context.Context, delta pubsub.Sequenced[store.TaskDelta]) error {
	if delta.Seq <= s.sent {
		return nil
	}
	if err := s.send(delta); err != nil {
		return err
	}
	return s.sendCounts(ctx)
}

func (s *boardStream) send(delta pubsub.Sequenced[store.TaskDelta]) error {
	// A deleted task comes without its owner; its id alone says nothing.
	if !delta.Value.Deleted && !s.viewer.Sees(delta.Value.Task) {
		return nil
	}
	name, body := "task-updated", any(delta.Value.Task)
	if delta.Value.Deleted {
		name, body = "task-deleted", map[string]string{"id": delta.Value.Task.ID.String()}
	}
	data, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		return err
	}
	s.sent = delta.Seq
	return s.out.EventID(s.board.eventID(delta.Seq), name, data)
}

// sendCounts sends the task counts of all workspaces with an open store, which
// are no part of the snapshot or a change.
func (s *boardStream) sendCounts(ctx context.Context) error {
	return s.out.JSON("active_groups", s.h.activeGroupInfos(ctx))
}
