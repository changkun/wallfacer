// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package auth

import (
	"context"
	"strings"
)

// An Identity is who sends a request.
type Identity struct {
	Sub   string // names the caller for good
	OrgID string // the organization they act for, empty for the personal account

	Service       bool // a program with an account of its own, not a person
	Administrator bool // of the whole installation, not of an organization
}

// identityCtxKey scopes the context value that carries the identity.
type identityCtxKey struct{}

// PrincipalFromContext returns who sends the request with this context, and
// false when nobody is known.
func PrincipalFromContext(ctx context.Context) (*Identity, bool) {
	id, _ := ctx.Value(identityCtxKey{}).(*Identity)
	return id, id != nil
}

// WithIdentity returns a context for a request of id. Whoever calls it has
// checked that the request is from them.
func WithIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, identityCtxKey{}, id)
}

// BearerToken extracts a token from an Authorization header value.
// Returns (token, true) only when the header matches the "Bearer "
// scheme with a non-empty token; other schemes (Basic, etc.) and
// empty bearers return ("", false).
func BearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	rest, ok := strings.CutPrefix(header, prefix)
	if !ok {
		return "", false
	}
	tok := strings.TrimSpace(rest)
	if tok == "" {
		return "", false
	}
	return tok, true
}
