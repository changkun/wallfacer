// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package github holds wallfacer's GitHub integration: the credential model
// for the brokered "Latere AI" GitHub App token, a principal-scoped token
// store, and the client that opens pull requests and comments on api.github.com.
//
// The token this package stores is a distinct credential from the latere.ai
// OIDC identity token (see [latere.ai/x/wallfacer/internal/handler] device
// auth): it is a GitHub App user-to-server credential granting repo-scoped
// access (contents, pull_requests, issues, metadata). It is obtained by
// brokering through the Latere identity service rather than a host `gh` login,
// so it works headless and in cloud. This package consumes that brokered
// token; it does not register the GitHub App or run the install flow (that is
// the identity service's responsibility).
//
// # Connected packages
//
// The HTTP handlers in [latere.ai/x/wallfacer/internal/handler] mount the
// /api/github/* routes over this package; [latere.ai/x/wallfacer/internal/auth]
// supplies the principal a token is scoped to.
//
// # Storage
//
// [FileStore] keeps one credential file per principal under a directory, mode
// 0600.
package github
