// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package flow is the catalog of flows, built in or kept by the user as files in
// a directory, and the order in which their steps run.
//
// A [Flow] is an ordered list of steps. Each step names a role of
// [latere.ai/x/wallfacer/internal/agents]; some run side by side, and some may
// be left out. [Execute] walks the steps and leaves the work of each one to its
// [Crew], which internal/runner implements. The built-in flow implement and the
// flows marked as agentic do not go through it; the runner has its own ways for
// them.
package flow
