// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package cli has one function for each subcommand of wallfacer.
//
//	run      the board: a server on the user's machine
//	status   what is on the board of a running server
//	doctor   what is missing before tasks can run
//	spec     creating and checking spec files
//	auth     signing in to latere.ai
//	web      the coordinator, over which signed-in boards share comments on specs
//
// run and web put a server together from the other packages; what a request
// does is in [latere.ai/x/wallfacer/internal/handler]. The table endpoints says
// which handler answers each route of
// [latere.ai/x/wallfacer/internal/apicontract] and what a request needs before
// it gets there.
package cli
