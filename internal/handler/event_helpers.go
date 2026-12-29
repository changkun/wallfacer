// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// insertEventOrLog writes to the history of a task of s. An event that cannot be
// written, because the disk fails or the task was deleted meanwhile, is logged
// and counted: what it tells of has happened all the same.
//
// The caller passes the store that the task came from. The store of the open
// workspace is another one after a switch, and work on a task goes on then.
func (h *Handler) insertEventOrLog(ctx context.Context, s *store.Store, taskID uuid.UUID, eventType store.EventType, data any) {
	if err := s.InsertEvent(ctx, taskID, eventType, data); err != nil {
		logger.Handler.Error("InsertEvent failed",
			"task", taskID, "event_type", eventType, "error", err)
		h.incAutoimplementAction("event_write", "error")
	}
}

// stampEventActor has the store name the person or service that ctx was made for in what
// it records. Without one, as for a caller who has only the key of the server, the record
// names nobody.
func stampEventActor(ctx context.Context) context.Context {
	if c, ok := auth.PrincipalFromContext(ctx); ok && c != nil {
		return store.WithActorPrincipal(ctx, c.Sub, actorTypeFor(c))
	}
	return ctx
}

// actorTypeFor picks the right store.ActorType for a claim set.
// Service principals produce "service"; everything else (user or
// agent) maps to "user", since agents acting on behalf of a user are
// attributionally indistinguishable from the user at the audit log
// level. Deeper delegated attribution went away with auth's agent
// delegation.
func actorTypeFor(c *auth.Identity) store.ActorType {
	if c.Service {
		return store.ActorService
	}
	return store.ActorUser
}

// recordOnce adds a sentence to the history of a task unless it is there since
// the task last changed its state. It is for what a watcher finds again on every
// round.
func (h *Handler) recordOnce(ctx context.Context, s *store.Store, taskID uuid.UUID, sentence string) {
	events, err := s.GetEvents(ctx, taskID)
	if err != nil {
		logger.Handler.Error("read the history of a task", "task", taskID, "error", err)
		return
	}
	for _, e := range slices.Backward(events) {
		var said struct {
			Result string `json:"result"`
		}
		if e.EventType == store.EventTypeStateChange {
			break
		}
		if e.EventType == store.EventTypeSystem && json.Unmarshal(e.Data, &said, jsonopt.Read) == nil && said.Result == sentence {
			return
		}
	}
	h.insertEventOrLog(ctx, s, taskID, store.EventTypeSystem, map[string]string{"result": sentence})
}

// counted puts a number and what it counts into a sentence.
func counted(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
