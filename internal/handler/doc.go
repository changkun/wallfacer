// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package handler answers the HTTP API of the Wallfacer server and runs the
// automation of the board.
//
// [Handler] has one method per route. The table of the routes is in package
// apicontract, and package cli connects the two. A method reads the request,
// calls the package that owns the data (store, runner, spec, agentsession,
// workspace) and writes the answer. Every refused request goes through the
// failures of failure.go, which give it a stable code and a sentence for the
// person at the console.
//
// The watchers of the automation (Handler.StartAutoPromoter and the others with
// that prefix) are goroutines that react to changes of the tasks.
package handler
