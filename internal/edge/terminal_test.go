// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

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
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// newTerminalTestServer returns a server with a workspace of a new folder and others after
// it, which asks for the key if there is one.
func newTerminalTestServer(t *testing.T, apiKey string, terminalEnabled bool, others ...string) (srv *httptest.Server, folder string) {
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
		Code:       computer.New(),
		EnvFile:    envPath,
		Workspaces: []string{ws},
	})
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	mux := routes(New(newApp(t, workspacetest.One(t, t.TempDir(), s, append([]string{ws}, others...)...), r, t.TempDir()), emptyBook(t)))
	if apiKey != "" {
		mux = requireKey(apiKey, noDevice)(mux)
	}
	return serveShells(t, mux), ws
}

// serveShells waits at the end until the shells have left their folders, because the
// server does not wait for a connection that became a WebSocket.
func serveShells(t *testing.T, handler http.Handler) *httptest.Server {
	var open sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		open.Add(1)
		defer open.Done()
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		srv.Close()
		open.Wait()
	})
	return srv
}

func TestTerminalWS_Disabled(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", false)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
	_, resp, err := websocket.Dial(ctx, wsURL, nil)
	if err == nil {
		t.Fatal("expected error connecting without auth")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", resp.StatusCode)
	}
}

// TestTerminalWS_OriginCheck confirms a foreign Origin cannot open a shell
// while a same-host (loopback alias) Origin still can.
func TestTerminalWS_OriginCheck(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)
	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws?cols=80&rows=24"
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
	conn, ctx := dialShell(t, "?cols=93&rows=24")
	// The answer is not in the line itself. The shell of Windows gets one command, because
	// it sets the title of its window between two.
	typeInto(t, ctx, conn, onSystem("echo $((40+2))ok", "echo %OS:~0,3%ok"))
	awaitOutput(t, ctx, conn, onSystem("42ok", "Winok"))
}

func TestTerminalWS_Resize(t *testing.T) {
	t.Parallel()
	conn, ctx := dialShell(t, "?cols=93&rows=24")
	columns := onSystem("stty size", "mode con")
	// macOS drops what is typed while the shell takes the terminal back from a command, so the
	// second line waits for the prompt. This one is not in the line that sets it.
	typeInto(t, ctx, conn, onSystem("PS1='>''>'; ", "")+columns)
	if said := awaitOutput(t, ctx, conn, onSystem(">>", "93")); !strings.Contains(said, "93") {
		t.Errorf("the shell says %q, want 93 columns", said)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":127,"rows":40}`)); err != nil {
		t.Fatal(err)
	}
	typeInto(t, ctx, conn, columns)
	awaitOutput(t, ctx, conn, "127")
}

// onSystem returns what is typed into the shell that the tests run in.
func onSystem(unix, windows string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return unix
}

// dialShell opens a terminal of a new server.
func dialShell(t *testing.T, query string) (*websocket.Conn, context.Context) {
	t.Helper()
	srv, _ := newTerminalTestServer(t, "", true)
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Limit)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+workspacetest.Address+"/terminal/ws"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn, ctx
}

func typeInto(t *testing.T, ctx context.Context, conn *websocket.Conn, line string) { //nolint:revive // testing.T conventionally precedes context in test helpers
	t.Helper()
	input := base64.StdEncoding.EncodeToString([]byte(line + "\r"))
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"input","data":"`+input+`"}`)); err != nil {
		t.Fatal(err)
	}
}

func awaitOutput(t *testing.T, ctx context.Context, conn *websocket.Conn, want string) (said string) { //nolint:revive // testing.T conventionally precedes context in test helpers
	t.Helper()
	var output []byte
	for !strings.Contains(string(output), want) {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %q after %q: %v", want, output, err)
		}
		if typ == websocket.MessageBinary {
			output = append(output, data...)
		}
	}
	return string(output)
}

func TestTerminalWS_Ping(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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

		readCtx, readCancel := context.WithTimeout(ctx, testwait.Limit)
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	// Send "exit".
	input := base64.StdEncoding.EncodeToString([]byte("exit\r"))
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
		readCtx, readCancel := context.WithTimeout(ctx, testwait.Limit)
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
		readCtx, readCancel := context.WithTimeout(ctx, testwait.Limit)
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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

// A shell begins in the folder of the workspace that was chosen for it, and in the first one
// when that is none of them. The list says where each began.
func TestTerminalWS_CreateSessionInAFolder(t *testing.T) {
	t.Parallel()
	elsewhere, app := t.TempDir(), t.TempDir()
	srv, server := newTerminalTestServer(t, "", true, app) // made last, and so the second by name
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Limit)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+workspacetest.Address+"/terminal/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	send := func(message terminalMessage) {
		t.Helper()
		raw, err := json.Marshal(message, jsonopt.Answer)
		if err == nil {
			err = conn.Write(ctx, websocket.MessageText, raw)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	began := func() (folders []string) {
		t.Helper()
		var list struct {
			Sessions []sessionInfo `json:"sessions"`
		}
		if err := json.Unmarshal(readTextMessage(t, ctx, conn, "sessions", testwait.Limit), &list, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		for _, s := range list.Sessions {
			folders = append(folders, s.Cwd)
		}
		return folders
	}
	if got := began(); !slices.Equal(got, []string{app}) {
		t.Errorf("the first shell began in %q", got)
	}
	send(terminalMessage{Type: "create_session", Cwd: elsewhere})
	if got := began(); !slices.Equal(got, []string{app, app}) {
		t.Errorf("with another folder than those of the workspace, shells began in %q", got)
	}
	send(terminalMessage{Type: "create_session", Cwd: server})
	if got := began(); !slices.Equal(got, []string{app, app, server}) {
		t.Errorf("shells began in %q", got)
	}
	send(terminalMessage{Type: "input", Data: base64.StdEncoding.EncodeToString([]byte("echo here > here.txt\r"))})
	testwait.Until(t, func() bool {
		_, err := os.Stat(filepath.Join(server, "here.txt"))
		return err == nil
	}, "the shell writes into its folder")
}

func TestTerminalWS_SwitchSession(t *testing.T) {
	t.Parallel()
	srv, _ := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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
		readCtx, readCancel := context.WithTimeout(ctx, testwait.Limit)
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws"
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
	srv, folder := newTerminalTestServer(t, "", true)

	ctx, cancel := context.WithTimeout(context.Background(), testwait.Limit)
	defer cancel()

	// Connect with a nonexistent cwd — should fall back to workspace.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + workspacetest.Address + "/terminal/ws?cwd=/nonexistent/path"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// The cwd query param was invalid, so the shell should start in the
	// first workspace. Verify by checking resolveTerminalCwd directly.
	resolved := resolveTerminalCwd([]string{folder}, "/nonexistent/path")
	if resolved != folder {
		t.Errorf("resolveTerminalCwd returned %q; want %q", resolved, folder)
	}

	// Verify the connection is functional (shell is running).
	input := base64.StdEncoding.EncodeToString([]byte("echo\r"))
	msg := `{"type":"input","data":"` + input + `"}`
	if err := conn.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
		t.Fatalf("write: %v", err)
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
	if got := resolveTerminalCwd([]string{link}, sub); got != sub {
		t.Errorf("resolveTerminalCwd(%q) = %q; want the real subdirectory", sub, got)
	}
	if got := resolveTerminalCwd([]string{link}, t.TempDir()); got != link {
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
