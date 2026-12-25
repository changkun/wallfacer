// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package agents is the catalog of agent roles: those that are built in, and
// those that the user keeps as files in a directory.
//
// A [Role] says what an agent is for, which prompt goes in front of its work and
// what it may do. How a role is run is decided in
// [latere.ai/x/wallfacer/internal/runner], under the role's slug, so the pages
// that show and combine roles do not depend on it.
package agents
