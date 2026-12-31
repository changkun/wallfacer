// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package edge is Wallfacer on the computer where the code is, for the one person
// who uses it. It has the agents, the folders and the credentials, and works without
// a network and without a sign-in. `wallfacer run` starts it with the console; it
// knows nothing of that command, so an app can start it too.
//
// It puts the server together from the other packages. [Start] shows how they are
// connected. What the program does is in [latere.ai/x/wallfacer/internal/core],
// and the answers to requests are in
// [latere.ai/x/wallfacer/internal/handler]; the table endpoints says which handler
// answers each route of [latere.ai/x/wallfacer/internal/apicontract] and what a
// request needs before it gets there.
//
// A request needs the server key unless it comes from this computer with a
// sign-in. Where several people meet is another program:
// [latere.ai/x/wallfacer/internal/server].
package edge
