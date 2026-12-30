// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package harness defines the abstraction over coding-agent CLIs
// (Claude Code, Codex, Grok Build, OpenCode, Pi, …) that wallfacer drives.
//
// A [Harness] is everything that is known about one of them: which program it is and
// how it is installed, what it can do, the [Command] for a [Request], and how a line of
// its output becomes an [Event]. A program is added with one file in this package, and
// nothing outside it asks which harness it deals with.
//
// [Lookup] finds a harness by its ID. internal/executor starts every program with it,
// and passes the env file on whole. internal/runner and internal/handler parse the
// output with it.
//
// [Topos] is a program too: that of Wallfacer itself, see internal/builtin. The server starts it
// as it starts the others.
package harness
