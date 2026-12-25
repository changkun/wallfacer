// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/workspace"
)

// repoRoot returns the repository root directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// This file is in internal/edge.
	return filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))
}

// testFS returns an fs.FS rooted at the repo root, used as the docs
// filesystem for BuildMux (which reads docs/guide and docs/internals).
func testFS(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS(repoRoot(t))
}

// writeFile writes a file and creates the folders it is in.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newHandler returns the handler of these workspaces, which the test closes.
func newHandler(t *testing.T, m *workspace.Manager, r runner.Interface, configDir string) *handler.Handler {
	h := handler.NewHandler(m, r, configDir, metrics.NewRegistry())
	t.Cleanup(h.Close)
	return h
}

// startServer is Start for a test, which it ends when that fails.
func startServer(t *testing.T, configDir string, cfg ServerConfig, vueDist, docsFS fs.FS) *ServerComponents {
	t.Helper()
	sc, err := Start(configDir, cfg, vueDist, docsFS)
	if err != nil {
		t.Fatalf("start the server: %v", err)
	}
	return sc
}
