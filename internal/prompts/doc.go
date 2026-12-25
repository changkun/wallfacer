// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package prompts renders the prompts of all agents from templates, and makes the
// keys that name the data directories of workspaces.
//
// The templates are part of the binary. A file with the same name in the user's
// directory (~/.wallfacer/prompts) replaces one. A new prompt needs its .tmpl
// file, its name in knownNames and a method of [Manager].
//
// [NewDataKey] makes the key of a new workspace, and [WorkspaceDataKey] the one
// that older versions derived from its folders.
package prompts
