// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package github knows what GitHub knows about a repository, and acts there for
// the person who connected their account.
//
// A [Connection] is made with a code that the person enters on GitHub. It is apart
// from the sign-in to a server, and its tokens are given to no agent. It answers
// for a branch as a whole ([Connection.State]) and for single pull requests and
// checks. Everything goes through a GitHub App ([App]), on github.com or on a
// GitHub Enterprise Server.
package github
