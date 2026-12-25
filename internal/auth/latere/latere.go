// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package latere finds out who sends a request through the sign-in at
// latere.ai: from a bearer token, which it checks against the public keys of the
// service ([OptionalAuth], [Auth]), or from the session cookie of a browser
// ([CookieAuth]). Either way auth.PrincipalFromContext returns who it is.
//
// It is a package of its own because the core of wallfacer reads who asks and
// has no library for sign-in. The commands put it in front of the core.
package latere

import (
	"net/http"
	"strings"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
)

// identityOf is what the core has to know of an identity of the service.
func identityOf(id authkit.Identity) *auth.Identity {
	return &auth.Identity{
		Sub: id.Sub, OrgID: id.OrgID,
		Service:       id.PrincipalType == "service",
		Administrator: id.Has(authkit.RolePlatformAdmin),
	}
}

// withIdentity attaches an identity to the context of the request.
func withIdentity(r *http.Request, id authkit.Identity) *http.Request {
	return r.WithContext(auth.WithIdentity(r.Context(), identityOf(id)))
}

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
//   - Bearer present, validation ok     -> inject the identity into ctx
//
// A nil validator returns next unchanged.
func OptionalAuth(v *jwt.Validator, next http.Handler) http.Handler {
	if v == nil {
		return next
	}
	bearerAuth := jwt.NewAuthenticator(v)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := bearerAuth.Authenticate(r); err == nil {
			next.ServeHTTP(w, withIdentity(r, id))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Auth validates a Bearer JWT and has refuse answer a request without a valid
// one; cause says what is wrong with it. Use this on routes that strictly
// require an authenticated principal. A nil validator returns next unchanged.
func Auth(v *jwt.Validator, refuse func(w http.ResponseWriter, r *http.Request, cause error), next http.Handler) http.Handler {
	if v == nil {
		return next
	}
	bearerAuth := jwt.NewAuthenticator(v)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := bearerAuth.Authenticate(r)
		if err != nil {
			refuse(w, r, err)
			return
		}
		next.ServeHTTP(w, withIdentity(r, id))
	})
}

// CookieAuth resolves the principal from the encrypted session cookie when no
// Bearer-sourced identity is already present, via the shared
// oidc.SessionAuthenticator (which trusts the AES-GCM-authenticated cookie —
// the platform-canonical posture). A nil client returns next unchanged.
//
// Behavior matrix:
//
//	identity already in ctx     -> pass through unchanged
//	no cookie / decode failure  -> pass through anonymous
//	cookie decodes              -> inject the identity, proceed
func CookieAuth(client *oidc.Client, next http.Handler) http.Handler {
	if client == nil {
		return next
	}
	sess := oidc.NewSessionAuthenticator(client)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, already := auth.PrincipalFromContext(r.Context()); already {
			next.ServeHTTP(w, r)
			return
		}
		id, err := sess.Authenticate(r)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, withIdentity(r, id))
	})
}
