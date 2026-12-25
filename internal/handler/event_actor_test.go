// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"testing"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/store"
)

// TestInsertEventOrLog_StampsActorFromClaims confirms the
// auth → store attribution bridge at the handler layer. A ctx with
// authkit.Identity produces an event stamped with the caller's sub and
// "user" actor type.
func TestInsertEventOrLog_StampsActorFromClaims(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.currentStore().CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "p", Timeout: 60})
	if err != nil {
		t.Fatal(err)
	}

	ctx := auth.WithIdentity(context.Background(), &authkit.Identity{Sub: "user-xyz", PrincipalType: "user"})
	h.insertEventOrLog(ctx, h.currentStore(), task.ID, store.EventTypeSystem, map[string]string{"msg": "claim-derived"})

	events, err := h.currentStore().GetEvents(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if last.ActorSub != "user-xyz" {
		t.Errorf("ActorSub = %q, want user-xyz", last.ActorSub)
	}
	if last.ActorType != "user" {
		t.Errorf("ActorType = %q, want user", last.ActorType)
	}
}

// TestInsertEventOrLog_ServicePrincipalMapsToService covers the
// branch where the claim set's principal_type is "service" (service
// accounts calling the API). The helper picks ActorService, not
// ActorUser.
func TestInsertEventOrLog_ServicePrincipalMapsToService(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.currentStore().CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "p", Timeout: 60})
	if err != nil {
		t.Fatal(err)
	}

	ctx := auth.WithIdentity(context.Background(), &authkit.Identity{Sub: "svc-1", PrincipalType: "service"})
	h.insertEventOrLog(ctx, h.currentStore(), task.ID, store.EventTypeSystem, map[string]string{"msg": "svc"})

	events, _ := h.currentStore().GetEvents(context.Background(), task.ID)
	last := events[len(events)-1]
	if last.ActorType != "service" {
		t.Errorf("ActorType = %q, want service", last.ActorType)
	}
}

// TestInsertEventOrLog_NoClaimsIsAnonymous covers local mode: no
// claims in context, event stamps with empty attribution (matches
// today's on-disk shape).
func TestInsertEventOrLog_NoClaimsIsAnonymous(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	task, err := h.currentStore().CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "p", Timeout: 60})
	if err != nil {
		t.Fatal(err)
	}
	h.insertEventOrLog(context.Background(), h.currentStore(), task.ID, store.EventTypeSystem, map[string]string{"msg": "anon"})

	events, _ := h.currentStore().GetEvents(context.Background(), task.ID)
	last := events[len(events)-1]
	if last.ActorSub != "" || last.ActorType != "" {
		t.Errorf("anon write leaked actor: (%q,%q)", last.ActorSub, last.ActorType)
	}
}
