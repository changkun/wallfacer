// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package cli has one function for each subcommand of wallfacer.
//
//	run      the board: a server on the user's machine
//	status   what is on the board of a running server
//	doctor   what is missing before tasks can run
//	spec     creating and checking spec files
//	auth     signing in to latere.ai
//	web      a server over which signed-in boards share comments on specs
//
// A command reads its flags and prints. What run starts is
// [latere.ai/x/wallfacer/internal/edge], and what web starts is
// [latere.ai/x/wallfacer/internal/server]. The two know nothing of each other,
// and this is the only package that knows both.
package cli
