// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package agentgraph runs an agent inside this process, with the runtime SDK topos
// (latere.ai/x/topos). It is the only package that knows topos: no other one imports the
// runtime, and nothing imports the packages of its engine, so the dependency stays the
// surface that is meant for others. A boundary test enforces that.
//
// It runs single agents. How several work on a task is the affair of
// [latere.ai/x/wallfacer/internal/flow], whatever each of them runs on.
package agentgraph
