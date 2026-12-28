// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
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
// filesystem for Routes (which reads docs/guide and docs/internals).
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

// newHandler returns the handler of these workspaces, which the test closes when it ends.
func newHandler(t *testing.T, m *workspace.Manager, r runner.Interface, configDir string) *handler.Handler {
	h := handler.NewHandler(m, r, configDir, metrics.NewRegistry())
	t.Cleanup(func() { // before the files of the test are removed
		h.Close()
		waittest.For(t, 10*time.Second, func() bool { return len(h.PendingBackground()) == 0 })
	})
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

// callRoute sends a request to a handler.
func callRoute(t *testing.T, fn http.HandlerFunc, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	fn(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
	return rec
}

// wantResponse checks the status code and that the body contains text.
func wantResponse(t *testing.T, rec *httptest.ResponseRecorder, code int, text string) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), text) {
		t.Fatalf("body = %q, want it to contain %q", rec.Body.String(), text)
	}
}

// emptyBook returns the schedule of a person who has connected no calendar.
func emptyBook(t *testing.T) *calendar.Book {
	t.Helper()
	dir := t.TempDir()
	return calendar.NewBook(dir, calendar.NewAccounts(dir, nil, nil))
}

// edgeOver returns the edge around a core that has one workspace with this folder.
func edgeOver(t *testing.T, folder string) *Edge {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".env"), "")
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	return New(newHandler(t, workspacetest.One(t, dir, s, folder), r, dir), emptyBook(t))
}

// routes returns the routes of an edge without a build of the console.
func routes(e *Edge) http.Handler {
	return e.Routes(metrics.NewRegistry(), IndexViewData{}, edgetest.Docs(), nil)
}

// noDevice lets no other device of the person in.
func noDevice(*http.Request) (*http.Request, context.CancelFunc, bool) { return nil, nil, false }
