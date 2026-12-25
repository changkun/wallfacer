// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package workspace keeps the user's workspaces and the store of each one that
// is open.
//
// A [Workspace] is a set of folders that tasks work in. Its identity and the key
// of its data do not follow from the folders, so folders can be added and
// removed without losing tasks or conversations. The [Manager] switches between
// workspaces, opens and closes their stores, and tells its subscribers.
//
// Workspaces are in workspaces.json of the configuration directory.
// [MigrateToWorkspaces] converts the older workspace-groups.json once. Data
// directories that belong to no workspace become dormant workspaces then.
package workspace
