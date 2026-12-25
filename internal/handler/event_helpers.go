// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// insertEventOrLog calls InsertEvent and logs any error via the structured
// logger and the autoimplement error counter. It is a convenience wrapper for
// call sites that cannot meaningfully recover from an event-write failure (e.g.
// the task was deleted between a status update and the subsequent event write,
// or the underlying trace file hit a disk error). Using this helper prevents
// silent state/event-log divergence while keeping autoimplement code paths clean.
//
// Also stamps the ctx with actor attribution (store.WithActorPrincipal)
// derived from auth.PrincipalFromContext so every handler-layer event
// write carries the caller's sub + actor type without requiring each
// handler to thread it manually.
func (h *Handler) insertEventOrLog(ctx context.Context, taskID uuid.UUID, eventType store.EventType, data any) {
	s, _ := h.currentStore()
	h.insertEventOrLogTo(ctx, s, taskID, eventType, data)
}

// insertEventOrLogTo is insertEventOrLog against an explicitly captured store.
// Background goroutines that outlive their originating request must capture the
// store once (via currentStore) and use this so every write targets the same
// store, rather than re-reading the lock-guarded h.store field which the
// workspace-switch subscription goroutine may reassign concurrently.
func (h *Handler) insertEventOrLogTo(ctx context.Context, s *store.Store, taskID uuid.UUID, eventType store.EventType, data any) {
	if s == nil {
		logger.Handler.Error("InsertEvent skipped: no store",
			"task", taskID, "event_type", eventType)
		h.incAutoimplementAction("event_write", "error")
		return
	}
	ctx = stampEventActor(ctx)
	if err := s.InsertEvent(ctx, taskID, eventType, data); err != nil {
		logger.Handler.Error("InsertEvent failed",
			"task", taskID, "event_type", eventType, "error", err)
		h.incAutoimplementAction("event_write", "error")
	}
}

// stampEventActor decorates ctx with actor info for downstream event
// writes. Priority:
//  1. A user/service principal already validated by the auth
//     middleware (OptionalAuth / CookieAuth).
//  2. Local anonymous ("") fallback.
//
// The API-key branch is not detected here because the static-key
// middleware does not currently propagate a principal; handler-layer
// writes from that path stamp as anonymous, matching today's
// attribution (the event records simply tell us "someone with the
// key" did it).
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
func actorTypeFor(c *authkit.Identity) store.ActorType {
	if c.PrincipalType == "service" {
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
	h.insertEventOrLogTo(ctx, s, taskID, store.EventTypeSystem, map[string]string{"result": sentence})
}

// counted puts a number and what it counts into a sentence.
func counted(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
