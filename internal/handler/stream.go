// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
)

// StreamTasks sends the tasks of the open workspace and every change to them as
// server-sent events, and follows when another workspace is opened. While none
// is open it waits for one.
//
//	snapshot      all live tasks, with include_archived=true the archived ones
//	              too; the first event of a workspace
//	task-updated  a task as it is now: created, changed, archived, taken out of
//	              the archive or restored
//	task-deleted  {"id"} of a task that was deleted
//	workspace     {"id"} of the workspace that is open now, empty for none; its
//	              snapshot follows
//	active_groups task counts of every workspace with an open store
//	heartbeat     nothing has happened
//
// A client that connects again with the id of the last event it received, in
// last_event_id or the Last-Event-ID header, gets the changes since then, or a
// snapshot when they are not known.
func (b *Board) StreamTasks(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	lastEventID := cmp.Or(query.Get("last_event_id"), r.Header.Get("Last-Event-ID"))

	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	stream.Flush() // without an open workspace the first event may be long in coming

	// Before the open workspace is read, so that no switch falls in between.
	id, switches := b.workspace.Subscribe()
	defer b.workspace.Unsubscribe(id)
	s := boardStream{
		out: stream, b: b, viewer: principalFromRequest(r),
		includeArchived: query.Get("include_archived") == "true",
	}
	defer s.leave()
	if err := s.resume(r.Context(), b.currentBoard(), lastEventID); err != nil {
		return
	}

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-switches:
			// A changed folder of the same workspace is announced here as well.
			if now := b.currentBoard(); now != s.board {
				err = s.switchTo(r.Context(), now)
			}
		case delta, ok := <-s.changes:
			if !ok { // too slow for the changes; the client connects again
				return
			}
			err = s.change(r.Context(), delta)
		case <-keepalive.C:
			err = stream.Heartbeat()
		}
		if err != nil {
			return
		}
	}
}
