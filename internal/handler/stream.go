// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
)

// StreamTasks sends the tasks of the workspace and every change to them as
// server-sent events. It ends when the workspace is deleted.
//
//	parts         the parts of the tasks in the snapshot that follows, see store.Part
//	snapshot      all live tasks, with include_archived=true the archived ones
//	              too
//	task-updated  a task as it is now: created, changed, archived, taken out of
//	              the archive or restored
//	part-updated  a part of a task as it is now
//	task-deleted  {"id"} of a task or a part that was deleted
//	counts        how many tasks are at work and waiting in every workspace of
//	              the viewer, this one included
//	previews      the previews of the workspace, all of them
//	agents        the agents that work in the workspace, all of them
//	production    {"waits"}, how many errors in production wait for the person
//	team          what is new on the board of a team that the workspace shows, first all
//	              of it, and null when it shows none any more
//	rules         the rules of the organization that hold for the workspace, and null
//	              without any
//	projects      the projects of the workspace, all of them
//	workspace     the workspace with its settings and the state of its automation, as
//	              GetWorkspace returns it, also when the server has changed that by itself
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
	// Before the tasks are read, so that no change falls in between.
	subscription, changes := b.store.Subscribe()
	defer b.store.Unsubscribe(subscription)
	elsewhere, changed := b.boards.changed.SubscribeWake()
	defer b.boards.changed.UnsubscribeWake(elsewhere)
	settings, set := b.boards.settings.SubscribeWake()
	defer b.boards.settings.UnsubscribeWake(settings)
	definitions, forget := b.runner.WatchDefinitions() // on which it depends what a new task runs
	defer forget()
	previews, unwatch := b.runner.Previews().Watch()
	defer unwatch()
	agents, unmind := b.runner.AtWork().Watch()
	defer unmind()
	wrong, ignore := b.production.Watch()
	defer ignore()

	s := boardStream{
		Board: b, out: stream, viewer: principalFromRequest(r),
		includeArchived: query.Get("include_archived") == "true",
	}
	if err := s.catchUp(r.Context(), lastEventID); err != nil {
		return
	}
	if err := s.sendCounts(); err != nil {
		return
	}
	if err := s.sendPreviews(r.Context()); err != nil {
		return
	}
	if err := s.sendAgents(r.Context()); err != nil {
		return
	}
	if err := s.sendProduction(r.Context()); err != nil {
		return
	}
	if err := s.sendTeam(); err != nil {
		return
	}
	if err := s.sendRules(); err != nil {
		return
	}
	if err := s.sendProjects(r.Context()); err != nil {
		return
	}
	if err := s.sendWorkspace(r); err != nil {
		return
	}

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case delta, ok := <-changes:
			if !ok { // too slow for the changes; the client connects again
				return
			}
			// A task can be for an error, which waits no more then.
			if err = s.change(delta); err == nil {
				err = s.sendProduction(r.Context())
			}
		case <-changed:
			if err = s.sendCounts(); err == nil {
				err = s.sendTeam()
			}
			if err == nil {
				err = s.sendRules()
			}
			if err == nil {
				err = s.sendProjects(r.Context())
			}
		case <-set:
			err = s.sendWorkspace(r)
		case <-definitions:
			err = s.sendWorkspace(r)
		case <-previews:
			err = s.sendPreviews(r.Context())
		case <-agents:
			err = s.sendAgents(r.Context())
		case <-wrong:
			err = s.sendProduction(r.Context())
		case <-keepalive.C:
			err = stream.Heartbeat()
		}
		if err != nil {
			return
		}
	}
}
