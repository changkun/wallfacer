// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Principal translation: turn a validated jwtauth.Claims in the request
// context into a store.Principal the domain layer can use. Kept as a
// one-function helper so every CreateTask / list / workspace-write
// site reads the same single line, and the store package never has
// to import internal/auth.

package handler

import (
	"context"
	"net/http"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/store"
)

// principalFromRequest returns the caller's store.Principal when the
// request was authenticated by cloud-mode middleware, or nil for
// anonymous callers. Nil matches today's local-mode behavior on the
// TasksForPrincipal filter: "unfiltered".
func principalFromRequest(r *http.Request) *store.Principal {
	return principalFrom(r.Context())
}

func principalFrom(ctx context.Context) *store.Principal {
	c, ok := auth.PrincipalFromContext(ctx)
	if !ok || c == nil {
		return nil
	}
	return &store.Principal{
		Sub:   c.Sub,
		OrgID: c.OrgID,
	}
}
