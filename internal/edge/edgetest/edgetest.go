// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package edgetest has the files that are built into Wallfacer, in short, for the
// tests that start an edge.
package edgetest

import (
	"io/fs"
	"testing/fstest"
)

// Console returns a build of the frontend with nothing but its page, so that
// BuildMux mounts the console without depending on a built frontend/dist
// (which is gitignored and absent in plain `go test`).
func Console() fs.FS {
	return fstest.MapFS{
		"frontend/dist/index.html": {Data: []byte("<!doctype html><head></head><body><div id=\"app\"></div></body>")},
	}
}

// Docs returns a small documentation in place of the embedded one.
func Docs() fstest.MapFS {
	return fstest.MapFS{
		"docs/guide/automation.md": {Data: []byte(
			"# Automation\n\nEach toggle drives one server-side watcher that promotes backlog tasks.\n")},
		"docs/guide/workspaces.md": {Data: []byte(
			"# Workspaces\n\nA workspace scopes every task to a directory on disk.\n")},
		"docs/internals/architecture.md": {Data: []byte(
			"# Architecture\n\nThe server embeds a watcher engine for automation lifecycles.\n")},
		"docs/guide/images/board.png": {Data: []byte("not markdown")},
	}
}
