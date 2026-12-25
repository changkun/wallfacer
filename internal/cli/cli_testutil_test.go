// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Shared test utilities for the cli package. These helpers resolve the
// repository root and provide an fs.FS suitable for BuildMux, which reads
// docs from a "docs/" subtree and serves the Vue SPA from a "frontend/dist/"
// subtree.
package cli

import (
	"io/fs"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"testing/fstest"
)

// repoRoot returns the repository root directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// This file is at internal/cli/cli_testutil_test.go, so root is ../../
	return filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))
}

// testFS returns an fs.FS rooted at the repo root, used as the docs
// filesystem for BuildMux (which reads docs/guide and docs/internals).
func testFS(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS(repoRoot(t))
}

// stubVueFS returns a build of the frontend with nothing but its page, so that
// BuildMux mounts the console without depending on a built frontend/dist
// (which is gitignored and absent in plain `go test`).
func stubVueFS(t *testing.T) fs.FS {
	t.Helper()
	return fstest.MapFS{
		"frontend/dist/index.html": {Data: []byte("<!doctype html><head></head><body><div id=\"app\"></div></body>")},
	}
}

// testDocsFS returns a small documentation in place of the embedded one.
func testDocsFS() fstest.MapFS {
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

// inWorkspace is the address of the workspace of [workspacetest.One] for
// somebody who is not signed in.
const inWorkspace = "/api/o/local/w/" + workspacetest.ID

// newHandler returns the handler of these workspaces, which the test closes.
func newHandler(t *testing.T, m *workspace.Manager, r runner.Interface, configDir string) *handler.Handler {
	h := handler.NewHandler(m, r, configDir, metrics.NewRegistry())
	t.Cleanup(h.Close)
	return h
}

// startServer is initServer for a test, which it ends when that fails.
func startServer(t *testing.T, configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) *ServerComponents {
	t.Helper()
	sc, err := initServer(configDir, cfg, vueDist, docsFS)
	if err != nil {
		t.Fatalf("start the server: %v", err)
	}
	return sc
}
