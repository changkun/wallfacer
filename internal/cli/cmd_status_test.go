// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"
)

// TestGroupByStatus verifies that tasks are correctly bucketed by their Status field.
func TestGroupByStatus(t *testing.T) {
	tasks := []taskSummary{
		{ID: "a", Status: "backlog"},
		{ID: "b", Status: "in_progress"},
		{ID: "c", Status: "backlog"},
		{ID: "d", Status: "done"},
		{ID: "e", Status: "failed"},
	}
	groups := groupByStatus(tasks)

	if got := len(groups["backlog"]); got != 2 {
		t.Errorf("backlog: got %d tasks, want 2", got)
	}
	if got := len(groups["in_progress"]); got != 1 {
		t.Errorf("in_progress: got %d tasks, want 1", got)
	}
	if got := len(groups["done"]); got != 1 {
		t.Errorf("done: got %d tasks, want 1", got)
	}
	if got := len(groups["failed"]); got != 1 {
		t.Errorf("failed: got %d tasks, want 1", got)
	}
	if got := len(groups["waiting"]); got != 0 {
		t.Errorf("waiting: got %d tasks, want 0", got)
	}
}

// TestGroupByStatusEmpty verifies that nil input produces an empty map.
func TestGroupByStatusEmpty(t *testing.T) {
	groups := groupByStatus(nil)
	if len(groups) != 0 {
		t.Errorf("expected empty map for nil input, got %v", groups)
	}
}

// TestFormatCost validates dollar-formatted cost output with 4 decimal places,
// including rounding behavior at the boundary.
func TestFormatCost(t *testing.T) {
	tests := []struct {
		input float64
		want  string
	}{
		{0.0023, "$0.0023"},
		{0.0, "$0.0000"},
		{1.5, "$1.5000"},
		{0.00001, "$0.0000"},
		{12.3456, "$12.3456"},
		{0.00005, "$0.0001"}, // rounding: 5 rounds up at 4th decimal
	}
	for _, tc := range tests {
		got := formatCost(tc.input)
		if got != tc.want {
			t.Errorf("formatCost(%v) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

// TestTruncate validates string truncation including multi-byte rune handling
// and the ellipsis suffix behavior.
func TestTruncate(t *testing.T) {
	tests := []struct {
		input string
		n     int
		want  string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hello…"},
		{"", 5, ""},
		{"exact", 5, "exact"},
		{"toolong", 4, "tool…"},
		{"αβγδε", 3, "αβγ…"}, // multi-byte rune handling
		{"αβγ", 3, "αβγ"},    // exact rune count, no ellipsis
	}
	for _, tc := range tests {
		got := truncate(tc.input, tc.n)
		if got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.input, tc.n, got, tc.want)
		}
	}
}

// TestStatusLabel validates that known statuses return their display names and
// unknown statuses get auto-capitalized.
func TestStatusLabel(t *testing.T) {
	if got := statusLabel("backlog"); got != "Backlog" {
		t.Fatalf("statusLabel(backlog) = %q, want Backlog", got)
	}
	if got := statusLabel("done"); got != "Done" {
		t.Fatalf("statusLabel(done) = %q, want Done", got)
	}
	if got := statusLabel("mystery"); got != "Mystery" {
		t.Fatalf("statusLabel(unknown) = %q, want Mystery", got)
	}
}

// serveWorkspaces answers like a server with the workspaces a and b, of which b
// was opened last and has the given tasks.
func serveWorkspaces(t *testing.T, tasks http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workspaces", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"workspaces":[{"id":"id-b","org":"local","name":"b"},{"id":"id-a","org":"local","name":"a"}]}`))
	})
	mux.HandleFunc("GET /api/o/local/w/id-a/tasks", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"22222222-of-a","status":"waiting"}]`))
	})
	mux.HandleFunc("GET /api/o/local/w/id-b/tasks", tasks)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// TestFetchTasks validates successful task list fetching and error handling for
// malformed JSON responses.
func TestFetchTasks(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ts := serveWorkspaces(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":"11111111-1111-1111-1111-111111111111","title":"A","status":"done","turns":1,"usage":{"cost_usd":1.23}}]`))
		})

		_, tasks, err := boardClient{addr: ts.URL}.board(t.Context())
		if err != nil {
			t.Fatalf("fetchTasks failed: %v", err)
		}
		if len(tasks) != 1 {
			t.Fatalf("expected 1 task, got %d", len(tasks))
		}
		if tasks[0].ID != "11111111-1111-1111-1111-111111111111" {
			t.Fatalf("unexpected task id: %s", tasks[0].ID)
		}
	})

	t.Run("invalid JSON", func(t *testing.T) {
		ts := serveWorkspaces(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		})

		if _, _, err := (boardClient{addr: ts.URL}).board(t.Context()); err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})
}

// TestPrintBoard verifies that the board output contains status headings,
// truncated task IDs, and cost totals.
func TestPrintBoard(t *testing.T) {
	tasks := []taskSummary{
		{ID: "1111111111111111111111111111111111111111", Title: "Short", Status: "done", Turns: 1, Usage: taskUsage{CostUSD: 0.1234}},
		{ID: "2222222222222222222222222222222222222222", Prompt: "Long prompt with many words", Status: "done", Turns: 2, Usage: taskUsage{CostUSD: 1.0}},
		{ID: "3333333333333333333333333333333333333333", Title: "Backlog", Status: "backlog", Turns: 0, Usage: taskUsage{CostUSD: 0.0}},
	}

	output := captureStdout(func() {
		printBoard("http://localhost:8080", "api", tasks)
	})

	for _, want := range []string{"Done", "Backlog", "Total:", "33333333", "$1.0000"} {
		if !bytes.Contains([]byte(output), []byte(want)) {
			t.Fatalf("expected output to contain %q, got: %s", want, output)
		}
	}
}

// TestRunStatus exercises both the formatted and --json output modes of the
// status subcommand against a mock HTTP server.
func TestRunStatus(t *testing.T) {
	ts := serveWorkspaces(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("include_archived") != "false" {
			t.Errorf("unexpected include_archived=%q", r.URL.Query().Get("include_archived"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"11111111-1111-1111-1111-111111111111","title":"A","status":"done","turns":1,"usage":{"cost_usd":0.1}}]`))
	})

	output := captureStdout(func() {
		RunStatus("", []string{"--addr", ts.URL})
	})
	if !bytes.Contains([]byte(output), []byte("Done")) || !bytes.Contains([]byte(output), []byte("11111111")) {
		t.Fatalf("expected board output, got: %s", output)
	}
	if strings.Contains(output, "\x1b") {
		t.Errorf("output to a pipe has escape codes: %q", output)
	}

	jsonOutput := captureStdout(func() {
		RunStatus("", []string{"--addr", ts.URL, "--json"})
	})
	if !bytes.Contains([]byte(jsonOutput), []byte("\"id\":\"11111111-1111-1111-1111-111111111111\"")) {
		t.Fatalf("expected raw JSON output, got: %s", jsonOutput)
	}
}

// TestRunStatus_NamedWorkspace checks that the command shows the board of the
// workspace it is asked for, by name or by id, and not the one opened last.
func TestRunStatus_NamedWorkspace(t *testing.T) {
	ts := serveWorkspaces(t, func(http.ResponseWriter, *http.Request) { t.Error("the tasks of the workspace b were read") })
	for _, name := range []string{"a", "id-a"} {
		output := captureStdout(func() { RunStatus("", []string{"-addr", ts.URL, "-workspace", name}) })
		if !strings.Contains(output, "22222222") || !strings.Contains(output, ts.URL+"  a ") {
			t.Errorf("-workspace %s: %s, want the task of a", name, output)
		}
	}
	if _, _, err := (boardClient{addr: ts.URL, workspace: "c"}).board(t.Context()); err == nil || !strings.Contains(err.Error(), `no workspace "c"`) {
		t.Errorf("an unknown workspace: %v", err)
	}
}

// TestFetchTasks_SendsBearer confirms the status command presents the
// server API key: a local instance always has one (generated at startup
// when none is configured), so an anonymous GET would 401.
func TestFetchTasks_SendsBearer(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer k-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/workspaces" {
			_, _ = w.Write([]byte(`{"workspaces":[{"id":"w","org":"local"}]}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer ts.Close()
	if _, _, err := (boardClient{addr: ts.URL, key: "k-123"}).board(t.Context()); err != nil {
		t.Fatalf("with key: %v", err)
	}
	if _, _, err := (boardClient{addr: ts.URL}).board(t.Context()); err == nil {
		t.Fatal("without key a 401 was taken for a board")
	}
}

// TestFetchTasks_ReadBodyError verifies that the client returns an error when
// the response body cannot be read.
func TestFetchTasks_ReadBodyError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Write header with a content-length that exceeds the actual body,
		// which causes the body read to fail. Use a hijack-based approach instead.
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		// Only write a few bytes then close the connection.
		if h, ok := w.(http.Hijacker); ok {
			conn, _, _ := h.Hijack()
			_ = conn.Close()
			return
		}
		// Fallback: write truncated body.
		_, _ = w.Write([]byte(`[`))
	}))
	defer ts.Close()

	_, _, err := boardClient{addr: ts.URL}.board(t.Context())
	if err == nil {
		t.Fatal("expected error when body read fails or JSON is truncated")
	}
}

// TestFetchTasks_ServerDown verifies that the client returns an error when
// the server is unreachable.
func TestFetchTasks_ServerDown(t *testing.T) {
	_, _, err := boardClient{addr: "http://127.0.0.1:1"}.board(t.Context())
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

// TestCommand_StatusFailures holds that a request that failed ends the command
// with exit code 1 and the reason, on its own in the JSON mode as well.
func TestCommand_StatusFailures(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Write(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	}))
	defer refusing.Close()
	garbled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	}))
	defer garbled.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	for _, tt := range []struct{ name, addr, flag, want string }{
		{"board, key refused", refusing.URL, "-json=false", "wallfacer: the server at " + refusing.URL + " answered 401 Unauthorized\n"},
		{"JSON, key refused", refusing.URL, "-json", "wallfacer: the server at " + refusing.URL + " answered 401 Unauthorized\n"},
		{"board, no server", gone.URL, "-json=false", "wallfacer: server not reachable at " + gone.URL},
		{"JSON, no server", gone.URL, "-json", "wallfacer: server not reachable at " + gone.URL},
		{"board, no board in the answer", garbled.URL, "-json=false", "wallfacer: read the answer of " + garbled.URL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runCommand(t, t.TempDir(), nil, "status", "-addr", tt.addr, tt.flag)
			if code != 1 || !strings.HasPrefix(out, tt.want) {
				t.Errorf("exit code %d, want 1 with %q; output:\n%s", code, tt.want, out)
			}
		})
	}
}

// captureStdout redirects os.Stdout to a pipe, runs fn, and returns
// everything written to stdout as a string.
func captureStdout(fn func()) string {
	old := os.Stdout
	r, w, _ := os.Pipe()
	defer func() {
		_ = r.Close()
	}()
	defer func() {
		_ = w.Close()
	}()
	defer func() { os.Stdout = old }()
	os.Stdout = w

	fn()

	_ = w.Close()

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}

// captureStderr redirects os.Stderr to a pipe, runs fn, and returns
// everything written to stderr as a string.
func captureStderr(fn func()) string {
	old := os.Stderr
	r, w, _ := os.Pipe()
	defer func() {
		_ = r.Close()
	}()
	defer func() {
		_ = w.Close()
	}()
	defer func() { os.Stderr = old }()
	os.Stderr = w

	fn()

	_ = w.Close()

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	return buf.String()
}
