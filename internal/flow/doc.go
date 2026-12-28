// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package flow is the catalog of flows, built in or kept by the user as files in
// a directory, and the order in which their steps run.
//
// A [Flow] is an ordered list of steps. Each step names a role of
// [latere.ai/x/wallfacer/internal/agents]; some are done side by side, and some judge the work
// and send it back. [Execute] walks the steps, and leaves the work of each one to the function
// that it is given, which is in internal/runner. There is no other way in which a task is
// worked on.
package flow
