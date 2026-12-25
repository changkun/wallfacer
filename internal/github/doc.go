// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package github opens pull requests and writes comments on GitHub for the
// signed-in user.
//
// The credential is a token of the Latere AI GitHub App. It is not the token of
// the sign-in to latere.ai, and it comes from the sign-in service ([HTTPBroker]),
// so it works without the gh command and on a server. A [Store] keeps it for
// each user; [FileStore] uses one file per user that only the owner can read.
// [Client] sends the requests to api.github.com.
package github
