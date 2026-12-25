// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package harness defines the abstraction over coding-agent CLIs
// (Claude Code, Codex, Cursor, OpenCode, Pi, …) that wallfacer drives.
//
// A [Harness] implementation owns two things: how to build the CLI's
// argv from a canonical [Request], and how to parse one line of its
// NDJSON event stream into a canonical [Event].
//
// [Lookup] finds a harness by its ID. internal/executor builds the
// command of every launch with it, and passes the env file on whole.
// internal/runner and internal/handler parse the output with it.
//
// [Topos] is the exception: its agents run inside the server, by
// internal/agentgraph, and have no command.
package harness
