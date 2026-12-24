// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// callRoute runs one handler on a request with the given body and path values
// (name, value pairs) and returns the recorded response.
func callRoute(t *testing.T, fn http.HandlerFunc, method, target, body string, pathValues ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for i := 0; i+1 < len(pathValues); i += 2 {
		req.SetPathValue(pathValues[i], pathValues[i+1])
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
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

// decodeResponse decodes a JSON response body into a value of type T.
func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v, jsonopt.Read); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

// gitOutput runs git in dir and returns its trimmed output.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// lockGitIndex leaves an index lock in the repository, so every git command
// that writes the index fails as it does while another git process runs.
func lockGitIndex(t *testing.T, repo string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, ".git", "index.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// rejectCommits installs a pre-commit hook that refuses every commit.
func rejectCommits(t *testing.T, repo string) {
	t.Helper()
	hooks := filepath.Join(repo, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// makeReadOnlyDir removes write permission from dir until the test ends. It
// skips the test where permissions do not stop the writer.
func makeReadOnlyDir(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("os.Chmod cannot enforce read-only directories on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes into read-only directories")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

// replaceWithFile removes path and puts a regular file there, so whatever
// expects a directory at path fails on every platform.
func replaceWithFile(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// replaceWithDir removes path and puts a non-empty directory there, so
// whatever reads, writes or removes a file at path fails on every platform.
func replaceWithDir(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// brokenBody is a request body whose connection breaks before it is read.
type brokenBody struct{ err error }

func (b brokenBody) Read([]byte) (int, error) { return 0, b.err }
func (brokenBody) Close() error               { return nil }

// callWithBrokenBody runs one handler on a request whose body fails with err.
func callWithBrokenBody(fn http.HandlerFunc, method, target string, err error) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.Body = brokenBody{err: err}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

// droppedClient is a streaming response whose client disconnects once text has
// been written: that write goes through and every later one fails. With an
// empty text every write fails.
type droppedClient struct {
	mu     sync.Mutex
	after  string
	header http.Header
	body   strings.Builder
	gone   bool
}

func newDroppedClient(after string) *droppedClient {
	return &droppedClient{after: after, header: http.Header{}, gone: after == ""}
}

func (c *droppedClient) Header() http.Header { return c.header }
func (c *droppedClient) WriteHeader(int)     {}
func (c *droppedClient) Flush()              {}

func (c *droppedClient) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone {
		return 0, errors.New("client disconnected")
	}
	c.body.Write(p)
	c.gone = strings.Contains(c.body.String(), c.after)
	return len(p), nil
}

// leave disconnects the client now.
func (c *droppedClient) leave() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gone = true
}

func (c *droppedClient) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.body.String()
}

// startStream runs a streaming handler in the background. The returned channel
// closes when the handler returns; the request ends with the test at the
// latest, and the test waits for the handler.
func startStream(t *testing.T, fn http.HandlerFunc, w http.ResponseWriter, target string) (done <-chan struct{}, cancel context.CancelFunc) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		fn(w, req)
	}()
	t.Cleanup(func() {
		stop()
		<-ended
	})
	return ended, stop
}

// readTestFile returns the content of a file of the workspace.
func readTestFile(t *testing.T, ws, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
