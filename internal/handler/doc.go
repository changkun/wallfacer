// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package handler is the core of wallfacer: it answers the requests about
// workspaces and what is in them, and runs the automation of each.
//
// A [Board] is one open workspace with all that belongs to it alone, and every
// route about a workspace is a method of it. [Handler] has what all boards share,
// opens and closes them, and has one method for each other route. The routes are
// in [latere.ai/x/wallfacer/internal/apicontract]; the part of the program that
// runs the core mounts them, and is its [Host].
//
// A method reads the request, calls the package that owns the data (store,
// runner, spec, agentsession, workspace) and writes the answer. Every refused
// request goes through [latere.ai/x/wallfacer/internal/failure], which gives it a
// stable code and a sentence for the person at the console.
//
// The watchers of the automation ([Board.StartAutoPromoter] and the others with
// that prefix) are goroutines that react to changes of the tasks of a board.
package handler
