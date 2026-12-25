// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package harness defines the abstraction over coding-agent CLIs
// (Claude Code, Codex, Cursor, OpenCode, Pi, …) that wallfacer drives.
//
// A [Harness] implementation owns three things: how to build the CLI's
// argv from a canonical [Request], how to parse one line of its
// NDJSON event stream into a canonical [Event], and how to project
// stored credentials into the env vars the CLI expects.
//
// [Lookup] finds a harness by its ID.
//
// This package is the canonical agent-CLI abstraction wired throughout
// production: the runner looks a [Harness] up to build
// argv, parse the NDJSON event stream, and project credentials for every
// sub-agent launch.
package harness
