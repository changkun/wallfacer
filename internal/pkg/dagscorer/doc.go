// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package dagscorer measures the longest chain of nodes that depend on a node.
//
// The store ranks tasks by it: the task that the longest chain of others waits
// for starts first. A cycle does not stop the count.
package dagscorer
