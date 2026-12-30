// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package builtin is the agent that is a part of Wallfacer. It needs a key and no other
// program: Wallfacer starts its own program again, as it starts Claude Code or Codex, and
// that process works on one prompt and ends (see [Main]). What the agent does is written on
// its output as lines of JSON, each a [harness.Event].
//
// The work itself is done by Topos (latere.ai/x/topos). This is the only package that may
// import it.
package builtin
