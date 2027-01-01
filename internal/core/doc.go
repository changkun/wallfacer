// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package core is what wallfacer does with workspaces, and it knows of no request.
//
// A [Board] is one open workspace with all that belongs to it alone: its tasks, its
// chats, its routines, and the switches and watchers of its automation. [App] has what
// all boards share, and opens and closes them.
//
// What it wants to know of the code it asks a [latere.ai/x/wallfacer/internal/place.Place],
// and it runs no git itself. For everything else a method calls the package that owns
// the data (store, runner, spec, agentsession, workspace) and returns what became of it.
// What it refuses is a [Refusal], with a failure that is declared beside it, see
// [latere.ai/x/wallfacer/internal/failure]. The API in
// [latere.ai/x/wallfacer/internal/handler] answers requests with both. The part of the
// program that runs the core is its [Host].
//
// The watchers of the automation ([Board.startAutoPromoter] and the others with
// that prefix) are goroutines that react to changes of the tasks of a board.
package core
