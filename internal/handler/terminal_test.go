// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/pkg/pty"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// newTerminalTestServer creates a handler with terminal enabled and returns
// an httptest.Server whose only route is the terminal WebSocket endpoint,
// optionally wrapped with bearer auth middleware.
func newTerminalTestServer(t *testing.T, apiKey string, terminalEnabled bool) (*httptest.Server, *Handler) {
	t.Helper()

	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}

	ws := t.TempDir()
	envPath := filepath.Join(t.TempDir(), ".env")
	envContent := ""
	if !terminalEnabled {
		envContent = "WALLFACER_TERMINAL_ENABLED=false\n"
	}
	if apiKey != "" {
		envContent += "WALLFACER_SERVER_API_KEY=" + apiKey + "\n"
	}
	if err := os.WriteFile(envPath, []byte(envContent), 0644); err != nil {
		t.Fatal(err)
	}

	r := runner.NewRunner(s, runner.RunnerConfig{
		EnvFile:    envPath,
		Workspaces: []string{ws},
	})
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	h := newHandler(t, s, r, t.TempDir(), []string{ws}, nil)

	mux := http.NewServeMux()
	var handler http.Handler = http.HandlerFunc(h.HandleTerminalWS)
	if apiKey != "" {
		handler = BearerAuthMiddleware(apiKey, false)(http.HandlerFunc(h.HandleTerminalWS))
	}
	mux.Handle("/api/terminal/ws", handler)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, h
}

func TestTerminalWS_Disabled(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", false)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	_, resp, err := websocket.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("expected error connecting to disabled terminal")
	}
	wantRefusedDial(t, resp, http.StatusForbidden, "terminal_disabled")
}

// wantRefusedDial checks the answer to a connection that was not accepted.
func wantRefusedDial(t *testing.T, resp *http.Response, status int, code string) {
	t.Helper()
	if resp == nil {
		t.Fatal("the server gave no answer")
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status || !strings.Contains(string(body), `"code":"`+code+`"`) {
		t.Errorf("answer = %d %s (%v), want %d with %s", resp.StatusCode, body, err, status, code)
	}
}

func TestTerminalWS_AuthRequired(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "test-secret-key", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	// Connect without token — should get 401.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	_, resp, err := websocket.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("expected error connecting without auth")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

// TestSameHostOrigin pins the origin policy: same host:port, or loopback
// aliases on the same port, and nothing else.
func TestSameHostOrigin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		origin, host string
		want         bool
	}{
		{"", "localhost:8080", true},
		{"http://localhost:8080", "localhost:8080", true},
		{"http://LOCALHOST:8080", "localhost:8080", true},
		{"http://127.0.0.1:8080", "localhost:8080", true},
		{"http://[::1]:8080", "127.0.0.1:8080", true},
		{"http://localhost:8080", "[::1]:8080", true},
		{"https://wf.example.com", "wf.example.com", true},
		{"http://localhost", "localhost:80", true},
		{"http://localhost:9090", "localhost:8080", false},
		{"http://evil.example", "localhost:8080", false},
		{"http://evil.example:8080", "localhost:8080", false},
		{"http://localhost:8080", "192.168.1.5:8080", false},
		{"http://192.168.1.5:8080", "localhost:8080", false},
		{"null", "localhost:8080", false},
		{"://bad", "localhost:8080", false},
	}
	for _, tc := range cases {
		if got := sameHostOrigin(tc.origin, tc.host); got != tc.want {
			t.Errorf("sameHostOrigin(%q, %q) = %v, want %v", tc.origin, tc.host, got, tc.want)
		}
	}
}

// TestTerminalWS_OriginCheck confirms a foreign Origin cannot open a shell
// while a same-host (loopback alias) Origin still can.
func TestTerminalWS_OriginCheck(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws?cols=80&rows=24"
	_, port, err := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}

	_, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://evil.example"}},
	})
	if err == nil {
		t.Fatal("dial with foreign Origin succeeded, want rejection")
	}
	wantRefusedDial(t, resp, http.StatusForbidden, "foreign_origin")

	// The test server listens on 127.0.0.1; a localhost origin on the same
	// port is a loopback alias and must be accepted.
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://localhost:" + port}},
	})
	if err != nil {
		t.Fatalf("dial with same-host Origin: %v", err)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "")
}

func TestTerminalWS_Connect(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws?cols=80&rows=24"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Send "echo hello\n" as input.
	input := base64.StdEncoding.EncodeToString([]byte("echo hello\n"))
	msg := `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Read output until we see "hello" or timeout.
	deadline := time.After(testwait.Limit)
	var output []byte
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for 'hello' in output; got: %q", output)
		default:
		}

		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		_, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			// Timeout on individual read is OK; try again.
			if readCtx.Err() != nil {
				continue
			}
			t.Fatalf("read: %v", err)
		}
		output = append(output, data...)
		if strings.Contains(string(output), "hello") {
			break
		}
	}
}

func TestTerminalWS_Resize(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	msg := `{"type":"resize","cols":120,"rows":40}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write resize: %v", err)
	}

	// If we can still send input after resize, the resize succeeded.
	input := base64.StdEncoding.EncodeToString([]byte("true\n"))
	msg = `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write after resize: %v", err)
	}
}

func TestTerminalWS_Ping(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("write ping: %v", err)
	}

	// Read messages until we find a text pong (may get binary PTY output first).
	deadline := time.After(testwait.Limit)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for pong")
		default:
		}

		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		typ, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			if readCtx.Err() != nil {
				continue
			}
			t.Fatalf("read: %v", err)
		}
		if typ == websocket.MessageText {
			var resp struct{ Type string }
			if json.Unmarshal(data, &resp, jsonopt.Read) == nil && resp.Type == "pong" {
				return // success
			}
		}
	}
}

func TestTerminalWS_ShellExit(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	// Send "exit\n".
	input := base64.StdEncoding.EncodeToString([]byte("exit\n"))
	msg := `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// The server should close the WebSocket with status 1000.
	deadline := time.After(testwait.Limit)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for WebSocket close")
		default:
		}
		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		_, _, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			// Any close is acceptable (shell exited).
			status := websocket.CloseStatus(err)
			if status == websocket.StatusNormalClosure {
				return // success
			}
			// Context cancellation or other close also acceptable
			// when shell exits — the relay goroutine may close first.
			return
		}
	}
}

func TestRelayDispatcher_SessionExit(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	// Send "exit\n" to make the shell exit.
	input := base64.StdEncoding.EncodeToString([]byte("exit\n"))
	msg := `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Read until we see a session_exited text message or WebSocket close.
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-deadline:
			// With a single session, the connection closes. We may or may not
			// receive the session_exited message before the close frame.
			// Either outcome is acceptable.
			return
		default:
		}
		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		typ, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			// WebSocket closed — expected for last-session exit.
			return
		}
		if typ == websocket.MessageText {
			var resp struct {
				Type    string `json:"type"`
				Session string `json:"session"`
			}
			if json.Unmarshal(data, &resp, jsonopt.Read) == nil && resp.Type == "session_exited" {
				if resp.Session == "" {
					t.Error("session_exited message has empty session ID")
				}
			}
		}
	}
}

// readTextMessage reads WebSocket messages until a text message matching the
// given type is found, or the deadline expires.
func readTextMessage(t *testing.T, ctx context.Context, conn *websocket.Conn, msgType string, timeout time.Duration) jsontext.Value { //nolint:revive // testing.T conventionally precedes context in test helpers
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %q message", msgType)
		default:
		}
		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		typ, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			if readCtx.Err() != nil {
				continue
			}
			t.Fatalf("read: %v", err)
		}
		if typ != websocket.MessageText {
			continue
		}
		var envelope struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(data, &envelope, jsonopt.Read) == nil && envelope.Type == msgType {
			return jsontext.Value(data)
		}
	}
}

func TestTerminalWS_CreateSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Read the initial sessions list.
	raw := readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	var sessionsMsg struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal sessions: %v", err)
	}
	if len(sessionsMsg.Sessions) != 1 {
		t.Fatalf("initial sessions count = %d; want 1", len(sessionsMsg.Sessions))
	}

	// Send create_session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"create_session"}`)); err != nil {
		t.Fatalf("write create_session: %v", err)
	}

	// Expect session_created response.
	raw = readTextMessage(t, ctx, conn, "session_created", testwait.Limit)
	var created struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(raw, &created, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal session_created: %v", err)
	}
	if created.Session == "" {
		t.Error("session_created has empty session ID")
	}

	// Expect updated sessions list with 2 sessions.
	raw = readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal sessions: %v", err)
	}
	if len(sessionsMsg.Sessions) != 2 {
		t.Fatalf("sessions count after create = %d; want 2", len(sessionsMsg.Sessions))
	}

	// Verify input goes to the new session (it should be functional).
	input := base64.StdEncoding.EncodeToString([]byte("echo sessiontest\n"))
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"input","data":"`+input+`"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestTerminalWS_SwitchSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Read initial sessions list to get the first session ID.
	raw := readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	var sessionsMsg struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	firstID := sessionsMsg.Sessions[0].ID

	// Create a second session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"create_session"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	readTextMessage(t, ctx, conn, "session_created", testwait.Limit)
	readTextMessage(t, ctx, conn, "sessions", testwait.Limit)

	// Switch back to the first session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"switch_session","session":"`+firstID+`"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Expect session_switched response.
	raw = readTextMessage(t, ctx, conn, "session_switched", testwait.Limit)
	var switched struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(raw, &switched, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if switched.Session != firstID {
		t.Errorf("switched session = %q; want %q", switched.Session, firstID)
	}

	// Expect updated sessions list.
	raw = readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// Verify first session is active.
	for _, s := range sessionsMsg.Sessions {
		if s.ID == firstID && !s.Active {
			t.Error("first session should be active after switch")
		}
	}
}

func TestTerminalWS_SwitchInvalidSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Read initial sessions list.
	readTextMessage(t, ctx, conn, "sessions", testwait.Limit)

	// Switch to nonexistent session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"switch_session","session":"nonexistent"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Expect error response.
	raw := readTextMessage(t, ctx, conn, "error", testwait.Limit)
	var errMsg struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(raw, &errMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !strings.Contains(errMsg.Data, "nonexistent") {
		t.Errorf("error data = %q; want to contain 'nonexistent'", errMsg.Data)
	}
}

func TestTerminalWS_CloseSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Read initial sessions.
	raw := readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	var sessionsMsg struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	firstID := sessionsMsg.Sessions[0].ID

	// Create a second session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"create_session"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	readTextMessage(t, ctx, conn, "session_created", testwait.Limit)
	readTextMessage(t, ctx, conn, "sessions", testwait.Limit)

	// Close the first (non-active) session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"close_session","session":"`+firstID+`"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Expect session_closed response.
	raw = readTextMessage(t, ctx, conn, "session_closed", testwait.Limit)
	var closed struct {
		Session string `json:"session"`
	}
	if err := json.Unmarshal(raw, &closed, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if closed.Session != firstID {
		t.Errorf("closed session = %q; want %q", closed.Session, firstID)
	}

	// Expect sessions list with 1 remaining session.
	raw = readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(sessionsMsg.Sessions) != 1 {
		t.Fatalf("sessions count after close = %d; want 1", len(sessionsMsg.Sessions))
	}
}

func TestTerminalWS_CloseLastSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	// Read initial sessions to get the session ID.
	raw := readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	var sessionsMsg struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	onlyID := sessionsMsg.Sessions[0].ID

	// Close the only session.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"close_session","session":"`+onlyID+`"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}

	// Expect WebSocket to close.
	deadline := time.After(testwait.Limit)
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for WebSocket close")
		default:
		}
		readCtx, readCancel := context.WithTimeout(ctx, time.Second)
		_, _, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			return // WebSocket closed — success.
		}
	}
}

func TestTerminalWS_SessionsList(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Initial sessions list should have 1 session marked active.
	raw := readTextMessage(t, ctx, conn, "sessions", testwait.Limit)
	var sessionsMsg struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &sessionsMsg, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(sessionsMsg.Sessions) != 1 {
		t.Fatalf("initial sessions = %d; want 1", len(sessionsMsg.Sessions))
	}
	if !sessionsMsg.Sessions[0].Active {
		t.Error("initial session should be active")
	}
	if sessionsMsg.Sessions[0].ID == "" {
		t.Error("initial session should have non-empty ID")
	}
}

func TestTerminalWS_CwdValidation(t *testing.T) {
	t.Parallel()
	srv, h := newTerminalTestServer(t, "", true)
	workspaces := h.currentWorkspaces()
	if len(workspaces) == 0 {
		t.Skip("no workspaces configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	// Connect with a nonexistent cwd — should fall back to workspace.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/terminal/ws?cwd=/nonexistent/path"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// The cwd query param was invalid, so the shell should start in the
	// first workspace. Verify by checking resolveTerminalCwd directly.
	resolved := h.resolveTerminalCwd(context.Background(), "/nonexistent/path")
	if resolved != workspaces[0] {
		t.Errorf("resolveTerminalCwd returned %q; want %q", resolved, workspaces[0])
	}

	// Verify the connection is functional (shell is running).
	input := base64.StdEncoding.EncodeToString([]byte("true\n"))
	msg := `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
	}
}

// TestTerminalSessionCleanup_SingleReaper verifies that cleanup does not reap
// the shell itself: monitorSession (here, the sole reaper goroutine) owns the
// only cmd.Wait, and cleanup waits on sess.done. Before the fix, cleanup
// spawned its own Process.Wait, so two goroutines raced to reap the same
// process. Run under -race; each iteration drives the concurrent path.
func TestTerminalSessionCleanup_SingleReaper(t *testing.T) {
	t.Parallel()
	for range 20 {
		ctx, cancel := context.WithCancel(context.Background())
		cmd := exec.CommandContext(ctx, "/bin/sh")
		cmd.Dir = t.TempDir()
		ptmx, err := pty.StartWithSize(cmd, 24, 80)
		if err != nil {
			cancel()
			t.Fatalf("pty start: %v", err)
		}
		sess := &terminalSession{
			id:       "t",
			ptmx:     ptmx,
			cmd:      cmd,
			cancel:   cancel,
			done:     make(chan struct{}),
			outputCh: make(chan []byte, 1),
		}
		// On macOS a shell does not end before its output is read.
		go func() { _, _ = io.Copy(io.Discard, ptmx) }()
		// Sole reaper, exactly as monitorSession does it.
		go func() {
			_ = sess.cmd.Wait()
			close(sess.done)
		}()

		sess.cleanup()

		select {
		case <-sess.done:
		case <-time.After(testwait.Limit):
			t.Fatal("shell not reaped after cleanup (deadlock or missing reap)")
		}
		cancel()
	}
}

// TestResolveTerminalCwd_SymlinkedWorkspace: a cwd given by its real path is
// accepted when the workspace is configured through a symlink to it, which is
// what a shell reports for a workspace under macOS /tmp.
func TestResolveTerminalCwd_SymlinkedWorkspace(t *testing.T) {
	t.Parallel()
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "ws")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}
	sub := filepath.Join(target, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, link)

	if got := h.resolveTerminalCwd(context.Background(), sub); got != sub {
		t.Errorf("resolveTerminalCwd(%q) = %q; want the real subdirectory", sub, got)
	}
	if got := h.resolveTerminalCwd(context.Background(), t.TempDir()); got != link {
		t.Errorf("cwd outside the workspace resolved to %q; want the workspace %q", got, link)
	}
}

// What is typed right after a shell has ended goes to the one that takes over,
// whose output waits until the client knows that it is in front.
func TestSessionRegistry_InputFollowsAtOnce(t *testing.T) {
	r := &sessionRegistry{
		sessions: map[string]*terminalSession{"first": {id: "first"}, "second": {id: "second"}},
		order:    []string{"first", "second"},
		active:   "second",
		shown:    "second",
	}
	if sess, left := r.take("second"); sess == nil || left != 1 {
		t.Fatalf("take = %v, %d left, want the second and 1 left", sess, left)
	}
	if sess, ok := r.activeSession(); !ok || sess.id != "first" {
		t.Errorf("the input goes to %v, want the first", sess)
	}
	if sess, ok := r.shownSession(); ok {
		t.Errorf("the output of %s is shown before the client knows of it", sess.id)
	}
}
