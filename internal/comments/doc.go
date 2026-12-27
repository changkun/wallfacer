// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package comments has what people write about lines of a file: a spec, a change of a
// task, or any other file of a workspace. It keeps the comments of a computer, finds the
// lines of each one again after the file has changed, puts comments into words for an
// agent, and reads from its answer what it says about each of them.
//
// Comments on specs that a team shares are kept by its server instead, see
// [latere.ai/x/wallfacer/internal/speccomment].
//
// The design is in specs/shared/comments-to-agents.md.
package comments
