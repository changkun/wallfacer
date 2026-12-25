// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Finds out who sends a request: a valid Authorization: Bearer <jwt>, or the
// cookie of a session, puts an *authkit.Identity into the context of the
// request. A server without a sign-in has no validator, and its requests carry
// no identity; WALLFACER_SERVER_API_KEY is its only gate.

package auth

import (
	"context"
	"net/http"
	"strings"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
)

// identityCtxKey scopes the context value used to carry the resolved principal
// through the middleware chain. A pointer (nil = anonymous) preserves the
// (identity, ok) presence semantics PrincipalFromContext exposes — distinct
// from authkit.IdentityFromContext, which cannot tell "absent" from "zero".
type identityCtxKey struct{}

// sessionTokenCtxKey carries the access token of the session a request came with.
type sessionTokenCtxKey struct{}

// BuildValidator constructs a jwt.Validator from the OIDC configuration.
// JWKS endpoint is auto-derived from cfg.AuthURL when not passed
// explicitly. Issuer validation is optional and only applied when an
// explicit issuer is passed or AUTH_ISSUER is set. Audience validation
// accepts exactly audience, which defaults to cfg.ClientID, and never the
// issuer, so a login token (addressed to the issuer alone) and a token
// minted for another service are both rejected; what this API takes is
// the actor token auth mints for this audience. Returns nil when
// cfg.AuthURL is empty.
//
// jwksURL and issuer override the derived defaults; pass "" for either
// to keep the default (empty issuer = skip iss check). The CLI boot
// path reads AUTH_JWKS_URL, AUTH_ISSUER and AUTH_AUDIENCE from the
// environment and forwards them here.
func BuildValidator(cfg oidc.Config, jwksURL, issuer, audience string) *jwt.Validator {
	if cfg.AuthURL == "" {
		return nil
	}
	if jwksURL == "" {
		jwksURL = strings.TrimRight(cfg.AuthURL, "/") + "/.well-known/jwks.json"
	}
	jc := jwt.Config{
		JWKSURL: jwksURL,
		Issuer:  issuer, // empty = skip iss check; operator sets AUTH_ISSUER to opt in
	}
	if audience == "" {
		audience = cfg.ClientID
	}
	if audience != "" {
		jc.Audiences = []string{audience}
	}
	return jwt.New(jc)
}

// OptionalAuth validates a Bearer JWT when present and injects the resolved
// Identity into the request context. Missing, malformed, or expired tokens pass
// through as anonymous rather than returning 401. Use this on routes that may
// identify the caller but never require it.
//
// Semantics:
//   - No Authorization header           -> pass through, no identity
//   - Authorization header not "Bearer" -> pass through, no identity
//   - Bearer present, validation fails  -> pass through, no identity
//   - Bearer present, validation ok     -> inject *authkit.Identity into ctx
//
// A nil validator returns next unchanged.
func OptionalAuth(v *jwt.Validator, next http.Handler) http.Handler {
	if v == nil {
		return next
	}
	bearerAuth := jwt.NewAuthenticator(v)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := bearerAuth.Authenticate(r); err == nil {
			next.ServeHTTP(w, withIdentity(r, &id))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Auth validates a Bearer JWT and rejects the request on failure with
// 401. Use this on routes that strictly require an authenticated
// principal. A nil validator returns next unchanged.
func Auth(v *jwt.Validator, next http.Handler) http.Handler {
	if v == nil {
		return next
	}
	bearerAuth := jwt.NewAuthenticator(v)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := bearerToken(r); !ok {
			writeUnauthorized(w, "missing bearer token")
			return
		}
		id, err := bearerAuth.Authenticate(r)
		if err != nil {
			writeUnauthorized(w, err.Error())
			return
		}
		next.ServeHTTP(w, withIdentity(r, &id))
	})
}

// CookieAuth resolves the principal from the encrypted session cookie when no
// Bearer-sourced identity is already present, via the shared
// oidc.SessionAuthenticator (which trusts the AES-GCM-authenticated cookie —
// the platform-canonical posture, replacing wallfacer's former bespoke
// re-validation). A nil client (local mode) returns next unchanged.
//
// Behavior matrix:
//
//	identity already in ctx     -> pass through unchanged
//	no cookie / decode failure  -> pass through anonymous
//	cookie decodes              -> inject *authkit.Identity, proceed
//
// The access token of the session goes along, for [SessionToken].
func CookieAuth(client *oidc.Client, next http.Handler) http.Handler {
	if client == nil {
		return next
	}
	sess := oidc.NewSessionAuthenticator(client)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, already := PrincipalFromContext(r.Context()); already {
			next.ServeHTTP(w, r)
			return
		}
		id, err := sess.Authenticate(r)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		r = withIdentity(r, &id)
		if session, err := client.GetSession(r); err == nil {
			r = r.WithContext(context.WithValue(r.Context(), sessionTokenCtxKey{}, session.AccessToken))
		}
		next.ServeHTTP(w, r)
	})
}

// SessionToken returns the access token with which the server can ask the
// identity service in the name of the person who sent the request, or "" when
// that person was not identified by a session. A bearer token wins over a
// session, and the session may then be the one of somebody else.
func SessionToken(ctx context.Context) string {
	id, ok := PrincipalFromContext(ctx)
	if !ok || id.AuthMethod != authkit.MethodCookie {
		return ""
	}
	token, _ := ctx.Value(sessionTokenCtxKey{}).(string)
	return token
}

// PrincipalFromContext returns the resolved Identity if the request was
// authenticated by OptionalAuth, Auth, or CookieAuth. The second return is
// false for anonymous requests (no header, expired token, local mode).
func PrincipalFromContext(ctx context.Context) (*authkit.Identity, bool) {
	c, ok := ctx.Value(identityCtxKey{}).(*authkit.Identity)
	if !ok || c == nil {
		return nil, false
	}
	return c, true
}

// WithIdentity returns a context carrying the given Identity. Exported so
// handler-layer tests can exercise downstream middleware without standing up a
// full JWKS server and signing a real token. Production code should only inject
// an Identity via OptionalAuth / Auth / CookieAuth after validation.
func WithIdentity(ctx context.Context, id *authkit.Identity) context.Context {
	return context.WithValue(ctx, identityCtxKey{}, id)
}

// withIdentity attaches an Identity to the request's context.
func withIdentity(r *http.Request, id *authkit.Identity) *http.Request {
	return r.WithContext(WithIdentity(r.Context(), id))
}

// BearerToken extracts a token from an Authorization header value.
// Returns (token, true) only when the header matches the "Bearer "
// scheme with a non-empty token; other schemes (Basic, etc.) and
// empty bearers return ("", false). Exported so consumers outside
// this package (e.g. handler.SandboxProxy) can reuse the canonical
// extractor instead of re-implementing it.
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

// bearerToken is the request-scoped wrapper used by the middleware
// helpers in this file.
func bearerToken(r *http.Request) (string, bool) {
	return BearerToken(r.Header.Get("Authorization"))
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized","message":` + quote(msg) + `}`))
}

// quote is a minimal JSON string-escape helper kept local to avoid
// pulling encoding/json just for one error body.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
