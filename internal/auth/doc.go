// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package auth finds out who sent a request, and refuses requests from callers
// who may not send them.
//
// A caller is known by a bearer token, which is checked against the public keys
// of the sign-in service ([OptionalAuth], [Auth]), or by the session cookie of
// a browser ([CookieAuth]). Either way [PrincipalFromContext] returns who it is.
//
// A server without a sign-in service has no validator and no client. The
// middleware then lets every request through, and nobody is known.
package auth
