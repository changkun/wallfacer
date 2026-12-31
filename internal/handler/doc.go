// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package handler is the API of wallfacer: it answers the requests about
// workspaces and what is in them.
//
// Every route about a workspace is a method of [Board], and each other route is one
// of [Handler]. Both wrap what they ask, [core.Board] and [core.App]. The routes are in
// [latere.ai/x/wallfacer/internal/apicontract], and the part of the program that runs
// the core mounts them.
//
// A method reads the request, asks the core and writes the answer. What needs no
// request to be decided is decided there. Every refused request goes through
// [latere.ai/x/wallfacer/internal/failure], which gives it a stable code and a
// sentence for the person at the console.
package handler
