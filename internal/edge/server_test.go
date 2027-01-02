// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// TestLoggingMiddleware_LogsWhatFails checks that a console that is open does not fill the
// log, and that what fails is in it. A request that its page has given up did not fail.
func TestLoggingMiddleware_LogsWhatFails(t *testing.T) {
	var log bytes.Buffer
	before := logger.Handler
	logger.Handler = slog.New(slog.NewTextHandler(&log, nil)) // from "info" on
	t.Cleanup(func() { logger.Handler = before })
	h := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("at") == "" {
			w.WriteHeader(http.StatusBadRequest)
		}
	}), metrics.NewRegistry())
	for _, path := range []string{"/", "/api/config?at=0", "/api/config", "/page/ticket/"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(gone, http.MethodGet, "/api/tasks", nil))
	if lines := strings.Count(log.String(), "\n"); lines != 1 || !strings.Contains(log.String(), `msg="GET /api/config" status=400`) {
		t.Errorf("the log has %s", log.String())
	}
}

// TestLoggingMiddleware_UnmatchedRoutesCollapseToSentinel verifies that
// requests with no matched mux pattern (r.Pattern empty, e.g. 404s) are
// recorded under a single "<unmatched>" route label rather than their raw URL
// path, which would give unbounded Prometheus label cardinality on path scans.
func TestLoggingMiddleware_UnmatchedRoutesCollapseToSentinel(t *testing.T) {
	reg := metrics.NewRegistry()
	h := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}), reg)

	for _, p := range []string{"/api/does-not-exist", "/another/unknown/path", "/random"} {
		rr := httptest.NewRecorder()
		// A bare handler never sets r.Pattern, mirroring an unmatched mux route.
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, p, nil))
	}

	var buf bytes.Buffer
	reg.WritePrometheus(&buf)
	out := buf.String()

	if got := strings.Count(out, `route="<unmatched>"`); got == 0 {
		t.Fatalf("expected an <unmatched> route series, got none:\n%s", out)
	}
	for _, p := range []string{"/api/does-not-exist", "/another/unknown/path", "/random"} {
		if strings.Contains(out, `route="`+p+`"`) {
			t.Fatalf("raw path %q must not appear as a metric label:\n%s", p, out)
		}
	}
}

// Everybody who reaches the server can send a method of their own making. The series of
// all of them is one.
func TestMetrics_CountInventedMethodsTogether(t *testing.T) {
	reg := metrics.NewRegistry()
	h := loggingMiddleware(http.NotFoundHandler(), reg)
	for _, method := range []string{"AAAA1", "AAAA2", http.MethodGet} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, "/random", nil))
	}
	var out strings.Builder
	reg.WritePrometheus(&out)
	for _, want := range []string{
		`wallfacer_http_requests_total{method="other",route="<unmatched>",status="404"} 2`,
		`wallfacer_http_requests_total{method="GET",route="<unmatched>",status="404"} 1`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the metrics lack %s", want)
		}
	}
	if strings.Contains(out.String(), "AAAA") {
		t.Errorf("the metrics have a series of an invented method:\n%s", &out)
	}
}

// TestRoutes_RoutesServeKnownPaths verifies that the mux returns the
// expected HTTP status codes for a selection of known paths (health, config,
// tasks, events, outputs).
func TestRoutes_RoutesServeKnownPaths(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	dataDir := filepath.Join(workdir, "data")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "task prompt"})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, worktrees, ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{}, testFS(t), edgetest.Console())

	paths := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/", http.StatusOK},
		{http.MethodGet, "/api/config", http.StatusOK},
		{http.MethodGet, "/api/debug/health", http.StatusOK},
		{http.MethodGet, workspacetest.Address + "/debug/spans", http.StatusOK},
		{http.MethodGet, "/api/debug/runtime", http.StatusOK},
		{http.MethodGet, workspacetest.Address + "/files", http.StatusOK},
		{http.MethodGet, workspacetest.Address + "/tasks", http.StatusOK},
		{http.MethodGet, workspacetest.Address + "/tasks/stream", http.StatusOK},
		{http.MethodGet, workspacetest.Address + "/tasks/" + task.ID.String() + "/events", http.StatusOK},
	}

	for _, tc := range paths {
		t.Run(fmt.Sprintf("%s %s", tc.method, tc.path), func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			rr := httptest.NewRecorder()

			// The SSE stream route never terminates on its own, so skip execution and
			// only verify that it is registered in the mux.
			if tc.path == workspacetest.Address+"/tasks/stream" {
				_, pattern := mux.Handler(req)
				if pattern != "GET "+apicontract.InWorkspace+"/tasks/stream" {
					t.Fatalf("expected route %s to be registered, got %q", tc.path, pattern)
				}
				return
			}

			mux.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("status for %s %s: got %d, want %d (body=%s)", tc.method, tc.path, rr.Code, tc.want, strings.TrimSpace(rr.Body.String()))
			}
		})
	}
}

// TestRoutes_DocsEndpoints verifies the docs API returns proper responses
// for listing docs and reading individual doc files.
func TestRoutes_DocsEndpoints(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, worktrees, ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{}, testFS(t), nil)

	// GET /api/docs should return a JSON array.
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/docs: status %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("expected JSON content type, got %q", ct)
	}

	// GET /api/docs/guide/usage should return markdown.
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/docs/guide/usage", nil)
	mux.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("GET /api/docs/guide/usage: status %d, want 200", rr2.Code)
	}

	// GET /api/docs/nonexistent should return 404.
	rr3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/api/docs/nonexistent", nil)
	mux.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusNotFound {
		t.Fatalf("GET /api/docs/nonexistent: status %d, want 404", rr3.Code)
	}

	// GET /api/docs/../etc/passwd should be rejected.
	rr4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodGet, "/api/docs/..%2F..%2Fetc%2Fpasswd", nil)
	// Manually set the path value to bypass URL canonicalization.
	req4.SetPathValue("slug", "../../etc/passwd")
	mux.ServeHTTP(rr4, req4)
	if rr4.Code != http.StatusBadRequest && rr4.Code != http.StatusNotFound {
		t.Fatalf("path traversal: status %d, want 400 or 404", rr4.Code)
	}
}

// TestRoutes_DocsAsset verifies the docs-asset route serves embedded images
// with the right content type, and rejects non-image extensions, traversal,
// and missing files — so doc screenshots referenced from guide markdown render
// in-app without leaking other embedded files.
func TestRoutes_DocsAsset(t *testing.T) {
	workdir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workdir, "worktrees"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, filepath.Join(workdir, "worktrees"), ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: filepath.Join(workdir, "worktrees"), Workspaces: []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()

	pngBytes := []byte("\x89PNG\r\n\x1a\nfake-png-bytes")
	docsFS := fstest.MapFS{
		"docs/guide/images/board.png": {Data: pngBytes},
		"docs/guide/board.md":         {Data: []byte("# Board\n")},
	}
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{}, docsFS, nil)

	// The path goes in the URL so the mux populates {path...} itself (a
	// pre-set PathValue would be overwritten during routing).
	get := func(urlPath string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/docs-asset/"+urlPath, nil)
		mux.ServeHTTP(rr, req)
		return rr
	}

	// A real image is served with the image content type and exact bytes.
	rr := get("guide/images/board.png")
	if rr.Code != http.StatusOK {
		t.Fatalf("asset: status %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content type %q, want image/png", ct)
	}
	if rr.Body.String() != string(pngBytes) {
		t.Fatalf("asset bytes mismatch")
	}

	// Non-image extensions (e.g. markdown) are rejected, so the route cannot
	// be used to read arbitrary embedded docs.
	if rr := get("guide/board.md"); rr.Code != http.StatusNotFound {
		t.Fatalf("markdown via asset route: status %d, want 404", rr.Code)
	}
	// Path traversal is rejected (%2F keeps the ".." in the captured value
	// instead of being cleaned away by the router).
	if rr := get("..%2F..%2Fetc%2Fpasswd.png"); rr.Code != http.StatusNotFound {
		t.Fatalf("traversal: status %d, want 404", rr.Code)
	}
	// Missing image is a 404.
	if rr := get("guide/images/missing.png"); rr.Code != http.StatusNotFound {
		t.Fatalf("missing asset: status %d, want 404", rr.Code)
	}
}

// TestRoutes_PageRoute lists, opens and deletes a page through the real mux, with
// a name that an address has to escape, and reaches nothing beside its folder.
func TestRoutes_PageRoute(t *testing.T) {
	workdir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workdir, "worktrees"), 0o755); err != nil {
		t.Fatal(err)
	}
	const deck = "<title>Deck</title><h1>slides</h1>"
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, filepath.Join(workdir, "worktrees"), ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: filepath.Join(workdir, "worktrees"), Workspaces: []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	mux := New(app, emptyBook(t)).Routes(metrics.NewRegistry(), IndexViewData{}, testFS(t), nil)

	data := filepath.Join(workdir, "data", workspacetest.DataKey)
	for path, text := range map[string]string{"pages/Release plan.html": deck, "beside.html": "<p>outside</p>"} {
		writeFile(t, filepath.Join(data, path), text)
	}

	ask := func(method, address string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(method, address, nil))
		return rr
	}

	list := ask(http.MethodGet, workspacetest.Address+"/pages")
	address := regexp.MustCompile(`/page/[A-Z0-9]+/Release%20plan.html`).FindString(list.Body.String())
	if list.Code != http.StatusOK || address == "" {
		t.Fatalf("list pages: status %d body %q", list.Code, list.Body.String())
	}
	rr := ask(http.MethodGet, address)
	if ct := rr.Header().Get("Content-Type"); rr.Code != http.StatusOK || rr.Body.String() != deck || ct != "text/html; charset=utf-8" {
		t.Fatalf("the page = %d %q as %q, want the deck", rr.Code, rr.Body.String(), ct)
	}
	for _, other := range []string{strings.TrimSuffix(address, "Release%20plan.html") + "..%2Fbeside.html", "/page/invented/Release%20plan.html"} {
		if rr := ask(http.MethodGet, other); rr.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", other, rr.Code)
		}
	}
	if rr := ask(http.MethodDelete, workspacetest.Address+"/pages?path=Release+plan.html"); rr.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rr.Code, rr.Body.String())
	}
	if rr := ask(http.MethodGet, address); rr.Code != http.StatusNotFound {
		t.Errorf("the page = %d after it was deleted, want 404", rr.Code)
	}
}

// TestRoutes_WithIDInvalidUUID verifies that routes about a task return 400
// when the UUID is malformed.
func TestRoutes_WithIDInvalidUUID(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, worktrees, ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{}, testFS(t), nil)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, workspacetest.Address+"/tasks/not-a-uuid/events", nil)
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid UUID, got %d", rr.Code)
	}
}

// TestRoutes_MetricsEndpoint verifies that the /metrics endpoint returns
// Prometheus-format text.
func TestRoutes_MetricsEndpoint(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, worktrees, ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{}, testFS(t), nil)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /metrics: status %d, want 200", rr.Code)
	}
	ct := rr.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/plain") {
		t.Fatalf("expected text/plain content type, got %q", ct)
	}
}

// TestRoutes_ServesVueSPA verifies that the routes mount the Vue SPA at "/"
// with the window.__WALLFACER__ runtime config injected, and that unmatched
// non-API GET paths fall back to the SPA index for client-side routing.
func TestRoutes_ServesVueSPA(t *testing.T) {
	workdir := t.TempDir()
	worktrees := filepath.Join(workdir, "worktrees")
	if err := os.MkdirAll(worktrees, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	s, err := storetest.NewFileStore(t, filepath.Join(workdir, "data"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(nil, worktrees, ""),
		EnvFile:      filepath.Join(workdir, ".env"),
		WorktreesDir: worktrees,
		Workspaces:   []string{workdir},
	})
	app := newApp(t, workspacetest.One(t, workdir, s, workdir), r, workdir)
	reg := metrics.NewRegistry()
	mux := New(app, emptyBook(t)).Routes(reg, IndexViewData{ServerAPIKey: "test-key"}, testFS(t), edgetest.Console())

	// "/" serves the injected SPA index. The key is released to a loopback
	// peer (httptest's default RemoteAddr is not loopback).
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:4321"
	req.Host = "localhost:8080"
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /: status %d, want 200", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected HTML content type, got %q", ct)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "window.__WALLFACER__") {
		t.Fatalf("expected window.__WALLFACER__ injection, got %q", body)
	}
	if !strings.Contains(body, `"test-key"`) {
		t.Fatalf("expected injected serverApiKey, got %q", body)
	}

	// Unmatched non-API paths fall back to the SPA index (history routing).
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/some/client/route", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /some/client/route: status %d, want 200 (SPA fallback)", rr.Code)
	}

	// A non-loopback anonymous peer gets the shell without the key: GET / is
	// public, so this is the one place an unauthenticated caller could read it.
	for _, path := range []string{"/", "/some/client/route"} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s (remote peer): status %d, want 200", path, rr.Code)
		}
		body = rr.Body.String()
		if strings.Contains(body, "test-key") {
			t.Fatalf("GET %s (remote peer): server API key leaked to an anonymous caller: %q", path, body)
		}
		if strings.Contains(body, "serverApiKey") {
			t.Fatalf("GET %s (remote peer): the page speaks of a key that it does not have: %q", path, body)
		}
	}

	// A remote peer that already holds the key (?token=, the form the SPA
	// uses for streams) receives it, so a LAN client can bootstrap with one URL.
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/?token=test-key", nil))
	if !strings.Contains(rr.Body.String(), `"test-key"`) {
		t.Fatalf("GET /?token=<key> (remote peer): expected injected key, got %q", rr.Body.String())
	}
}

// TestStatusResponseWriter_HijackNotSupported verifies that Hijack returns an
// error when the underlying writer doesn't implement http.Hijacker.
func TestStatusResponseWriter_HijackNotSupported(t *testing.T) {
	rr := httptest.NewRecorder()
	sw := &statusResponseWriter{ResponseWriter: rr, status: http.StatusOK}

	// httptest.ResponseRecorder does not implement Hijacker, so this should
	// return an error about the underlying writer.
	_, _, err := sw.Hijack()
	if err == nil {
		t.Fatal("expected error from Hijack on non-Hijacker writer")
	}
	if !strings.Contains(err.Error(), "does not implement http.Hijacker") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

// fakeHijackWriter implements http.ResponseWriter and http.Hijacker for testing.
type fakeHijackWriter struct {
	http.ResponseWriter
}

func (f *fakeHijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, nil
}

// TestStatusResponseWriter_HijackSupported verifies that Hijack delegates to
// the underlying writer when it implements http.Hijacker.
func TestStatusResponseWriter_HijackSupported(t *testing.T) {
	rr := httptest.NewRecorder()
	hw := &fakeHijackWriter{ResponseWriter: rr}
	sw := &statusResponseWriter{ResponseWriter: hw, status: http.StatusOK}

	conn, rw, err := sw.Hijack()
	if err != nil {
		t.Fatalf("expected no error from Hijack, got: %v", err)
	}
	// The fake returns nil for both.
	if conn != nil || rw != nil {
		t.Fatalf("expected nil conn and rw from fake hijacker")
	}
}

// fakeAddr is a net.Addr that returns a string without a host:port separator,
// triggering the SplitHostPort error path in normalizeBrowserVisibleHostPort.
type fakeAddr string

func (f fakeAddr) Network() string { return "tcp" }
func (f fakeAddr) String() string  { return string(f) }

// TestNormalizeBrowserVisibleHostPort_InvalidAddr verifies the fallback when
// the address cannot be parsed by net.SplitHostPort.
func TestNormalizeBrowserVisibleHostPort_InvalidAddr(t *testing.T) {
	addr := fakeAddr("no-port-here")
	got := normalizeBrowserVisibleHostPort(":8080", addr)
	if got != "no-port-here" {
		t.Fatalf("expected raw addr string, got %q", got)
	}
}

// TestBrowserURL holds where the browser is sent for each kind of address that
// -addr takes.
func TestBrowserURL(t *testing.T) {
	for addr, want := range map[string]string{
		":8080":          "http://localhost:4000",
		"0.0.0.0:8080":   "http://localhost:4000",
		"[::]:8080":      "http://localhost:4000",
		"127.0.0.1:8080": "http://127.0.0.1:4000",
		"[::1]:8080":     "http://[::1]:4000",
		"board.test:80":  "http://board.test:4000",
	} {
		if got := browserURL(addr, 4000); got != want {
			t.Errorf("browserURL(%q) = %s, want %s", addr, got, want)
		}
	}
}

func TestNormalizeBrowserVisibleHostPort(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		actual    string
		want      string
	}{
		{"wildcard with localhost fallback", ":8080", "0.0.0.0:8080", "localhost:8080"},
		{"ipv6 wildcard", ":8080", "[::]:8080", "localhost:8080"},
		{"specific host preserved", "127.0.0.1:9090", "127.0.0.1:9090", "127.0.0.1:9090"},
		{"requested host used for wildcard", "myhost:0", "0.0.0.0:12345", "myhost:12345"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, err := net.ResolveTCPAddr("tcp", tc.actual)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			got := normalizeBrowserVisibleHostPort(tc.requested, addr)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestStart_MetricsScrapesGauges verifies that the Prometheus metrics
// endpoint triggers the gauge callbacks registered during Start.
func TestStart_MetricsScrapesGauges(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("# empty\n"), 0600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text",
		Addr:      ":0",
		DataDir:   filepath.Join(configDir, "data"),
		EnvFile:   envFile,
	}, testFS(t), testFS(t))
	defer sc.Shutdown()

	// Start the server in the background.
	go func() { _ = sc.Srv.Serve(sc.Ln) }()

	// Scrape /metrics to trigger gauge callbacks.
	resp, err := http.Get(fmt.Sprintf("http://localhost:%d/metrics", sc.ActualPort))
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics: status %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	metricsText := string(body)

	// Verify gauge metrics appear.
	for _, want := range []string{
		"wallfacer_circuit_breaker_open",
		"wallfacer_background_goroutines",
	} {
		if !strings.Contains(metricsText, want) {
			t.Errorf("expected %q in metrics output", want)
		}
	}
}

// TestStart_PortFallback verifies that when the requested port is taken,
// Start falls back to a free port.
func TestStart_PortFallback(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("# empty\n"), 0600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	// First, bind a port to occupy it.
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	occupiedPort := ln.Addr().(*net.TCPAddr).Port
	defer func() { _ = ln.Close() }()

	// Now try to init server on the same port.
	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text",
		Addr:      fmt.Sprintf(":%d", occupiedPort),
		DataDir:   filepath.Join(configDir, "data"),
		EnvFile:   envFile,
	}, testFS(t), testFS(t))
	defer sc.Shutdown()

	// It should have found a different port.
	if sc.ActualPort == occupiedPort {
		t.Fatalf("expected fallback to different port, got same port %d", occupiedPort)
	}
	if sc.ActualPort == 0 {
		t.Fatal("expected non-zero fallback port")
	}
}
