// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// From the identity in the context of a request to the person whom the store
// writes down. The store imports no internal/auth, so each place that needs one
// calls this.

package handler

import (
	"context"
	"net/http"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/store"
)

// principalFromRequest returns who sends the request, or nil when nobody is
// signed in, who may see everything.
func principalFromRequest(r *http.Request) *store.Principal {
	return principalFrom(r.Context())
}

func principalFrom(ctx context.Context) *store.Principal {
	c, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil
	}
	return &store.Principal{
		Sub:   c.Sub,
		OrgID: c.OrgID,
	}
}
