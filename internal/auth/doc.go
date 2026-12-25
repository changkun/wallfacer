// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package auth holds who sent a request, for everybody who has to know it.
//
// The part of the program that answers the requests of people puts an [Identity]
// into the context of each, once it has checked who they are: a command with the
// sign-in at latere.ai does it with [latere.ai/x/wallfacer/internal/auth/latere].
// [PrincipalFromContext] reads it. The package has no library for sign-in, and
// neither does the core of wallfacer, which knows a caller only by it.
package auth
