// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"latere.ai/x/pkg/relpath"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/pty"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// terminalSession holds the state for a single PTY-backed shell session.
type terminalSession struct {
	id       string
	ptmx     *os.File
	cmd      *exec.Cmd
	cancel   context.CancelFunc
	done     chan struct{} // closed when the shell process exits
	outputCh chan []byte   // PTY output pumped by a reader goroutine
}

// sessionRegistry manages multiple terminal sessions per WebSocket connection.
type sessionRegistry struct {
	mu       sync.Mutex
	sessions map[string]*terminalSession
	order    []string        // the sessions as they were opened
	active   string          // ID of the session in front, which gets the input
	shown    string          // ID of the session whose output the client gets; empty until it knows of a new one in front
	switchCh chan struct{}   // signaled when the shown session changes
	connCtx  context.Context // connection-level context
}

// create spawns a new PTY-backed shell session and registers it as the active session.
func (r *sessionRegistry) create(connCtx context.Context, shell, cwd string, cols, rows int) (string, error) {
	id := uuid.New().String()
	ctx, cancel := context.WithCancel(connCtx)

	cmd := exec.CommandContext(ctx, shell)
	cmd.Dir = cwd
	cmd.Env = os.Environ()

	ptmx, err := pty.StartWithSize(cmd, uint16(rows), uint16(cols))
	if err != nil {
		cancel()
		return "", err
	}

	outputCh := make(chan []byte, 64)
	sess := &terminalSession{
		id:       id,
		ptmx:     ptmx,
		cmd:      cmd,
		cancel:   cancel,
		done:     make(chan struct{}),
		outputCh: outputCh,
	}

	// Reader goroutine: pump PTY output into the channel.
	// Runs for the lifetime of the session. Closes outputCh when PTY closes.
	go func() {
		defer close(outputCh)
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				data := bytes.Clone(buf[:n])
				select {
				case outputCh <- data:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	r.mu.Lock()
	r.sessions[id] = sess
	r.order = append(r.order, id)
	r.active, r.shown = id, id
	r.mu.Unlock()

	// Signal the relay to pick up the new active session.
	r.notifySwitch()

	return id, nil
}

// switchTo changes the active session and signals the relay dispatcher.
func (r *sessionRegistry) switchTo(id string) bool {
	r.mu.Lock()
	_, ok := r.sessions[id]
	if !ok {
		r.mu.Unlock()
		return false
	}
	r.active, r.shown = id, id
	r.mu.Unlock()
	r.notifySwitch()
	return true
}

// notifySwitch sends a non-blocking signal on switchCh.
func (r *sessionRegistry) notifySwitch() {
	select {
	case r.switchCh <- struct{}{}:
	default:
	}
}

// monitorSession waits for a session's shell to exit and handles cleanup.
func (r *sessionRegistry) monitorSession(sess *terminalSession, connCancel context.CancelFunc, conn *websocket.Conn) {
	_ = sess.cmd.Wait()
	close(sess.done)
	r.handleSessionExit(sess.id, connCancel, conn)
}

// take removes a session. When it was the active one, the one opened before it,
// else the one after, gets the input from now on; showNext shows its output.
// left counts the sessions that remain. The caller cleans up the session.
func (r *sessionRegistry) take(id string) (sess *terminalSession, left int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[id]
	if !ok {
		return nil, len(r.sessions)
	}
	at := slices.Index(r.order, id)
	r.order = slices.Delete(r.order, at, at+1)
	delete(r.sessions, id)
	if r.active == id {
		r.active, r.shown = "", ""
		if len(r.order) > 0 {
			r.active = r.order[max(at-1, 0)]
		}
	}
	return sess, len(r.sessions)
}

// showNext tells the client which sessions are left. It names the one that
// takes over before that one's output is relayed, so the client never draws
// the output under another tab.
func (r *sessionRegistry) showNext(conn *websocket.Conn) {
	r.sendSessionsList(conn)
	r.mu.Lock()
	r.shown = r.active
	r.mu.Unlock()
	r.notifySwitch()
}

// handleSessionExit removes a session whose shell has ended. With the last one
// the connection ends too.
func (r *sessionRegistry) handleSessionExit(id string, connCancel context.CancelFunc, conn *websocket.Conn) {
	sess, left := r.take(id)
	if sess == nil {
		return
	}
	sess.cleanup()

	r.send(conn, terminalEvent{Type: "session_exited", Session: id})
	if left == 0 {
		connCancel()
		_ = conn.Close(websocket.StatusNormalClosure, "shell exited")
		return
	}
	r.showNext(conn)
}

// get retrieves a session by ID.
func (r *sessionRegistry) get(id string) (*terminalSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[id]
	return sess, ok
}

// remove closes a session and returns how many are left.
func (r *sessionRegistry) remove(id string) int {
	sess, left := r.take(id)
	if sess != nil {
		sess.cleanup()
	}
	return left
}

// closeAll cleans up all sessions.
func (r *sessionRegistry) closeAll() {
	r.mu.Lock()
	all := make([]*terminalSession, 0, len(r.sessions))
	for _, s := range r.sessions {
		all = append(all, s)
	}
	r.sessions = make(map[string]*terminalSession)
	r.order = nil
	r.active, r.shown = "", ""
	r.mu.Unlock()

	for _, s := range all {
		s.cleanup()
	}
}

// activeSession returns the currently active session.
func (r *sessionRegistry) activeSession() (*terminalSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[r.active]
	return sess, ok
}

// shownSession returns the session whose output the client gets.
func (r *sessionRegistry) shownSession() (*terminalSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[r.shown]
	return sess, ok
}

// sameHostOrigin reports whether a browser Origin belongs to this server:
// the origin's host:port equals the request Host, or both are loopback
// aliases (localhost, 127.0.0.1, ::1) on the same port. An empty Origin
// passes, matching CSRFMiddleware: browsers always send it on a WebSocket
// upgrade, so an absent header is a non-browser client that could not have
// been driven by a foreign page.
func sameHostOrigin(origin, host string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, host) {
		return true
	}
	originHost, originPort := splitHostPortDefault(u.Host, u.Scheme)
	reqHost, reqPort := splitHostPortDefault(host, "http")
	return isLoopbackHost(originHost) && isLoopbackHost(reqHost) && originPort == reqPort
}

// splitHostPortDefault splits host[:port], filling the scheme's default port
// (443 for https/wss, 80 otherwise) when none is given.
func splitHostPortDefault(hostport, scheme string) (host, port string) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host = strings.Trim(hostport, "[]")
		port = ""
	}
	if port == "" {
		port = "80"
		if scheme == "https" || scheme == "wss" {
			port = "443"
		}
	}
	return host, port
}

// isLoopbackHost reports whether host names the local machine: the literal
// "localhost" or a loopback IP.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

var failTerminalDisabled = newFailure(http.StatusForbidden, "terminal_disabled",
	"The terminal is switched off on this server. Switch it on in the settings file to use it.")

// HandleTerminalWS upgrades to a WebSocket connection and relays I/O
// between the client and a host shell via a PTY.
func (h *Handler) HandleTerminalWS(w http.ResponseWriter, r *http.Request) {
	// Gate on WALLFACER_TERMINAL_ENABLED (defaults to true for local use).
	if h.envFile != "" {
		cfg, err := envconfig.Parse(h.envFile)
		if err == nil && !cfg.TerminalEnabled {
			fail(w, r, failTerminalDisabled, nil)
			return
		}
	}

	if !h.requireVisibleWorkspace(w, r) {
		return
	}

	cols := parseIntParam(r, "cols", 80)
	rows := parseIntParam(r, "rows", 24)
	cwd := r.URL.Query().Get("cwd")
	cwd = h.resolveTerminalCwd(r.Context(), cwd)

	// A WebSocket upgrade is not covered by CORS: any page the developer has
	// open could dial ws://localhost:<port>/api/terminal/ws and get a shell.
	// Only origins on this server's own host (or a loopback alias of it on
	// the same port) are accepted. The check runs here rather than through
	// AcceptOptions.OriginPatterns because that matcher is filepath.Match,
	// which reads the brackets in "[::1]:8080" as a character class.
	if !sameHostOrigin(r.Header.Get("Origin"), r.Host) {
		fail(w, r, failForeignOrigin, nil)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Origin verified by sameHostOrigin above.
	})
	if err != nil {
		logger.Handler.Error("terminal: websocket accept failed", "error", err)
		return
	}

	connCtx, connCancel := context.WithCancel(r.Context())
	defer connCancel()

	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
		if _, err := os.Stat(shell); err != nil {
			shell = "/bin/sh"
		}
	}

	registry := &sessionRegistry{
		sessions: make(map[string]*terminalSession),
		switchCh: make(chan struct{}, 1),
		connCtx:  connCtx,
	}

	sessionID, err := registry.create(connCtx, shell, cwd, cols, rows)
	if err != nil {
		logger.Handler.Error("terminal: pty start failed", "error", err)
		_ = conn.Close(websocket.StatusInternalError, "failed to start shell")
		return
	}

	// Start process monitor for the initial session.
	sess, _ := registry.get(sessionID)
	go registry.monitorSession(sess, connCancel, conn)

	// Send initial sessions list to the client.
	registry.sendSessionsList(conn)

	var wg sync.WaitGroup
	wg.Add(2)

	// PTY → WebSocket: relay output from the active session.
	// Each session gets a reader goroutine that pumps PTY data into a channel.
	// The relay goroutine selects on the active session's channel plus switchCh.
	go func() {
		defer wg.Done()
		var activeCh <-chan []byte
		var activeID string

		resolveActive := func() {
			sess, ok := registry.shownSession()
			if !ok {
				activeCh = nil
				activeID = ""
				return
			}
			if sess.id == activeID {
				return // already reading from this session
			}
			activeID = sess.id
			activeCh = sess.outputCh
		}

		resolveActive()
		for {
			if activeCh == nil {
				select {
				case <-registry.switchCh:
					resolveActive()
					continue
				case <-connCtx.Done():
					return
				}
			}

			select {
			case data, ok := <-activeCh:
				if !ok {
					// No more output from this one, though its shell may run on.
					activeCh = nil
					continue
				}
				if writeErr := conn.Write(connCtx, websocket.MessageBinary, data); writeErr != nil {
					return
				}
			case <-registry.switchCh:
				resolveActive()
			case <-connCtx.Done():
				return
			}
		}
	}()

	// WebSocket → PTY: relay client input to the active session.
	go func() {
		defer wg.Done()
		// Without the client nobody is left to end the shells. The relay above
		// would notice only at their next output, which may never come.
		defer connCancel()
		for {
			typ, data, err := conn.Read(connCtx)
			if err != nil {
				return
			}
			if typ != websocket.MessageText {
				continue
			}
			var msg terminalMessage
			if err := json.Unmarshal(data, &msg, jsonopt.Read); err != nil {
				continue
			}
			switch msg.Type {
			case "input":
				decoded, err := base64.StdEncoding.DecodeString(msg.Data)
				if err != nil {
					continue
				}
				if active, ok := registry.activeSession(); ok {
					_, _ = active.ptmx.Write(decoded)
				}
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					if active, ok := registry.activeSession(); ok {
						_ = pty.Setsize(active.ptmx, uint16(msg.Rows), uint16(msg.Cols))
					}
				}
			case "ping":
				registry.send(conn, terminalEvent{Type: "pong"})
			case "create_session":
				newID, createErr := registry.create(connCtx, shell, cwd, cols, rows)
				if createErr != nil {
					registry.send(conn, terminalEvent{Type: "error", Data: "failed to create session"})
					continue
				}
				newSess, _ := registry.get(newID)
				go registry.monitorSession(newSess, connCancel, conn)
				registry.send(conn, terminalEvent{Type: "session_created", Session: newID})
				registry.sendSessionsList(conn)
			case "switch_session":
				if !registry.switchTo(msg.Session) {
					registry.send(conn, terminalEvent{Type: "error", Data: "session not found: " + msg.Session})
					continue
				}
				registry.send(conn, terminalEvent{Type: "session_switched", Session: msg.Session})
				registry.sendSessionsList(conn)
			case "close_session":
				if _, ok := registry.get(msg.Session); !ok {
					registry.send(conn, terminalEvent{Type: "error", Data: "session not found: " + msg.Session})
					continue
				}
				left := registry.remove(msg.Session)
				registry.send(conn, terminalEvent{Type: "session_closed", Session: msg.Session})
				if left == 0 {
					connCancel()
					_ = conn.Close(websocket.StatusNormalClosure, "all sessions closed")
					return
				}
				registry.showNext(conn)
			}
		}
	}()

	wg.Wait()
	registry.closeAll()
}

// terminalMessage is the JSON envelope for client→server messages.
type terminalMessage struct {
	Type    string `json:"type"`
	Data    string `json:"data,omitempty"`
	Cols    int    `json:"cols,omitzero"`
	Rows    int    `json:"rows,omitzero"`
	Session string `json:"session,omitempty"`
}

// sessionInfo describes a session in the sessions list message.
type sessionInfo struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
}

// sendSessionsList sends the sessions in the order they were opened, and says
// which one is in front.
func (r *sessionRegistry) sendSessionsList(conn *websocket.Conn) {
	r.mu.Lock()
	infos := make([]sessionInfo, 0, len(r.order))
	for _, id := range r.order {
		infos = append(infos, sessionInfo{ID: id, Active: id == r.active})
	}
	r.mu.Unlock()

	r.send(conn, terminalEvent{Type: "sessions", Sessions: infos})
}

// terminalEvent is the JSON envelope for server→client messages.
type terminalEvent struct {
	Type     string        `json:"type"`
	Data     string        `json:"data,omitempty"`
	Session  string        `json:"session,omitempty"`
	Sessions []sessionInfo `json:"sessions,omitzero"`
}

// send tells the client what happened. A client that is gone needs no message,
// and the loop that reads from it notices.
func (r *sessionRegistry) send(conn *websocket.Conn, event terminalEvent) {
	payload, err := json.Marshal(event, jsonopt.Write)
	if err != nil {
		logger.Handler.Error("terminal: encode message", "type", event.Type, "error", err)
		return
	}
	_ = conn.Write(r.connCtx, websocket.MessageText, payload)
}

// cleanup sends SIGHUP to the shell process group (graceful hangup signal),
// waits up to 2 seconds for the process to exit, then sends SIGKILL if
// still alive. The negative PID targets the entire process group so child
// processes spawned by the shell are also terminated.
func (s *terminalSession) cleanup() {
	s.cancel()
	if s.cmd.Process != nil {
		// SIGHUP to process group. Wait for the process to be reaped by
		// monitorSession (the sole owner of cmd.Wait) via sess.done rather
		// than calling Process.Wait here — two goroutines reaping the same
		// process race on its internal state. SIGKILL on timeout guarantees
		// the process dies so cmd.Wait unblocks and closes done.
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		}
	}
	_ = s.ptmx.Close()
}

// resolveTerminalCwd validates the requested cwd against active workspaces.
// Falls back to the first workspace, or os.TempDir() if none configured.
func (h *Handler) resolveTerminalCwd(ctx context.Context, cwd string) string {
	workspaces := h.visibleWorkspaces(ctx)

	if cwd != "" {
		abs, err := filepath.Abs(cwd)
		if err == nil {
			// Accept if it's within any active workspace, resolving symlinks
			// on both sides so a workspace under a symlinked root (macOS /tmp)
			// matches the path the shell reports for it.
			for _, ws := range workspaces {
				if inside, err := relpath.Contains(ws, abs); err == nil && inside {
					if info, err := os.Stat(abs); err == nil && info.IsDir() {
						return abs
					}
				}
			}
		}
	}

	if len(workspaces) > 0 {
		return workspaces[0]
	}
	return os.TempDir()
}

// parseIntParam reads an integer query parameter with a default fallback.
func parseIntParam(r *http.Request, name string, fallback int) int {
	v := r.URL.Query().Get(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
