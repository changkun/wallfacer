// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package harness defines the abstraction over coding-agent CLIs
// (Claude Code, Codex, Cursor, OpenCode, Pi, …) that wallfacer drives.
//
// A [Harness] implementation owns two things: how to build the CLI's
// argv from a canonical [Request], and how to parse one line of its
// NDJSON event stream into a canonical [Event].
//
// [Lookup] finds a harness by its ID.
package harness
