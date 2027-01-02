// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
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

// newApp returns the app with these workspaces, which the test closes when it ends.
func newApp(t *testing.T, m *workspace.Manager, r runner.Interface, configDir string) *core.App {
	app := core.New(m, r, configDir, metrics.NewRegistry())
	t.Cleanup(func() { // before the files of the test are removed
		app.Close()
		testwait.For(t, func() bool { return len(app.PendingBackground()) == 0 })
	})
	return app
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
	r := runner.NewRunner(s, runner.RunnerConfig{Code: computer.With(nil, filepath.Join(dir, "worktrees"), ""), EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	return New(newApp(t, workspacetest.One(t, dir, s, folder), r, dir), emptyBook(t))
}

// routes returns the routes of an edge without a build of the console.
func routes(e *Edge) http.Handler {
	return e.Routes(metrics.NewRegistry(), IndexViewData{}, edgetest.Docs(), nil)
}

// noDevice lets no other device of the person in.
func noDevice(*http.Request) (*http.Request, context.CancelFunc, bool) { return nil, nil, false }

// occupyPort binds an OS-assigned port for the life of the test and returns
// it, so a server asked for that port has to fall back to another one. It is
// the address that runServerOn asks for: on macOS and Windows one listener can
// have a port on all addresses and another the same port on one of them.
func occupyPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Errorf("close occupying listener: %v", err)
		}
	})
	return ln.Addr().(*net.TCPAddr).Port
}

// runServerOn boots the run tree asked to listen on port, with env as the
// content of its env file, and returns it with its config directory.
func runServerOn(t *testing.T, port int, env string) (*ServerComponents, string) {
	t.Helper()
	configDir := t.TempDir()
	return runServerIn(t, configDir, port, env), configDir
}

// runServerIn is runServerOn with a config directory that there is already.
func runServerIn(t *testing.T, configDir string, port int, env string) *ServerComponents {
	t.Helper()
	// Lookup prefers the shell over the env file, so a redirect URL exported
	// in the developer's shell would decide these tests.
	t.Setenv("AUTH_REDIRECT_URL", "")
	envFile := filepath.Join(configDir, ".env")
	writeFile(t, envFile, env)
	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text",
		Addr:      fmt.Sprintf("127.0.0.1:%d", port),
		DataDir:   filepath.Join(configDir, "data"),
		EnvFile:   envFile,
	}, edgetest.Console(), testFS(t))
	t.Cleanup(sc.Shutdown)
	return sc
}

// serve runs one request through the server's whole middleware stack.
func serve(sc *ServerComponents, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	sc.Srv.Handler.ServeHTTP(w, req)
	return w
}
