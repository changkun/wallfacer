// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/pty"
)

// terminalSession is one shell.
type terminalSession struct {
	id       string
	cwd      string // where the shell began
	term     *pty.Terminal
	cancel   context.CancelFunc // stops the goroutine that fills outputCh
	outputCh chan []byte        // what the shell printed; closed when nothing more comes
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

// create starts a shell in cwd, which becomes the active session.
func (r *sessionRegistry) create(connCtx context.Context, cwd string, size pty.Size) (string, error) {
	term, err := pty.Start(cwd, size, pty.Shell())
	if err != nil {
		return "", err
	}
	id := uuid.New().String()
	ctx, cancel := context.WithCancel(connCtx)
	outputCh := make(chan []byte, 64)
	sess := &terminalSession{id: id, cwd: cwd, term: term, cancel: cancel, outputCh: outputCh}

	go func() {
		defer close(outputCh)
		buf := make([]byte, 32*1024)
		for {
			n, err := term.Read(buf)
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
	<-sess.term.Done()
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

var failTerminalDisabled = failure.New(http.StatusForbidden, "terminal_disabled",
	"The terminal is switched off on this server. Switch it on in the settings file to use it.")

// HandleTerminalWS relays between a WebSocket connection and shells on this computer.
func HandleTerminalWS(b *handler.Board, w http.ResponseWriter, r *http.Request) {
	// Gate on WALLFACER_TERMINAL_ENABLED (defaults to true for local use).
	if b.EnvFile() != "" {
		cfg, err := envconfig.Parse(b.EnvFile())
		if err == nil && !cfg.TerminalEnabled {
			failTerminalDisabled.Answer(w, r, nil)
			return
		}
	}

	size := pty.Size{Cols: parseSizeParam(r, "cols", 80), Rows: parseSizeParam(r, "rows", 24)}
	cwd := r.URL.Query().Get("cwd")
	cwd = resolveTerminalCwd(b.Folders(), cwd)

	// A WebSocket upgrade is not covered by CORS: any page the developer has
	// open could dial the terminal of a server on localhost and get a shell.
	// Only origins on this server's own host (or a loopback alias of it on
	// the same port) are accepted. The check runs here rather than through
	// AcceptOptions.OriginPatterns because that matcher is filepath.Match,
	// which reads the brackets in "[::1]:8080" as a character class.
	if !fromOwnPage(r) {
		failure.ForeignOrigin.Answer(w, r, nil)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // fromOwnPage has done it.
	})
	if err != nil {
		logger.Handler.Error("terminal: websocket accept failed", "error", err)
		return
	}

	connCtx, connCancel := context.WithCancel(r.Context())
	defer connCancel()

	registry := &sessionRegistry{
		sessions: make(map[string]*terminalSession),
		switchCh: make(chan struct{}, 1),
		connCtx:  connCtx,
	}

	sessionID, err := registry.create(connCtx, cwd, size)
	if err != nil {
		logger.Handler.Error("terminal: start a shell", "error", err)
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

	// Terminal → WebSocket: relay output from the active session.
	// Each session has a goroutine that pumps its output into a channel.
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

	// WebSocket → terminal: relay client input to the active session.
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
					_, _ = active.term.Write(decoded)
				}
			case "resize":
				if active, ok := registry.activeSession(); ok && msg.Cols > 0 && msg.Rows > 0 {
					// It fails only for a shell that is ending.
					_ = active.term.Resize(pty.Size{Cols: msg.Cols, Rows: msg.Rows})
				}
			case "ping":
				registry.send(conn, terminalEvent{Type: "pong"})
			case "create_session":
				newID, createErr := registry.create(connCtx, resolveTerminalCwd(b.Folders(), cmp.Or(msg.Cwd, cwd)), size)
				if createErr != nil {
					logger.Handler.Error("terminal: start another shell", "error", createErr)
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
	Cols    uint16 `json:"cols,omitzero"`
	Rows    uint16 `json:"rows,omitzero"`
	Session string `json:"session,omitempty"`
	Cwd     string `json:"cwd,omitempty"` // where the shell of create_session begins
}

// sessionInfo describes a session in the sessions list message.
type sessionInfo struct {
	ID     string `json:"id"`
	Cwd    string `json:"cwd"` // where its shell began
	Active bool   `json:"active"`
}

// sendSessionsList sends the sessions in the order they were opened, and says
// which one is in front.
func (r *sessionRegistry) sendSessionsList(conn *websocket.Conn) {
	r.mu.Lock()
	infos := make([]sessionInfo, 0, len(r.order))
	for _, id := range r.order {
		infos = append(infos, sessionInfo{ID: id, Cwd: r.sessions[id].cwd, Active: id == r.active})
	}
	r.mu.Unlock()

	r.send(conn, terminalEvent{Type: "sessions", Sessions: infos, WindowsBuild: pty.WindowsBuild()})
}

// terminalEvent is the JSON envelope for server→client messages.
type terminalEvent struct {
	Type     string        `json:"type"`
	Data     string        `json:"data,omitempty"`
	Session  string        `json:"session,omitempty"`
	Sessions []sessionInfo `json:"sessions,omitzero"`
	// WindowsBuild tells the console what to expect of the terminals of Windows, which
	// draw their lines again after a new size.
	WindowsBuild uint32 `json:"windows_build,omitzero"`
}

// send tells the client what happened. A client that is gone needs no message,
// and the loop that reads from it notices.
func (r *sessionRegistry) send(conn *websocket.Conn, event terminalEvent) {
	payload, err := json.Marshal(event, jsonopt.Answer)
	if err != nil {
		logger.Handler.Error("terminal: encode message", "type", event.Type, "error", err)
		return
	}
	_ = conn.Write(r.connCtx, websocket.MessageText, payload)
}

// cleanup ends the shell and what runs in it.
func (s *terminalSession) cleanup() {
	s.cancel()
	s.term.Close()
}

// resolveTerminalCwd validates the requested cwd against the folders of the workspace.
// Falls back to the first workspace, or os.TempDir() if none configured.
func resolveTerminalCwd(workspaces []string, cwd string) string {
	if cwd != "" {
		abs, err := filepath.Abs(cwd)
		if err == nil {
			// Accept if it's within any of them, resolving symlinks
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

// parseSizeParam reads the width or height of a terminal from the address.
func parseSizeParam(r *http.Request, name string, fallback uint16) uint16 {
	n, err := strconv.ParseUint(r.URL.Query().Get(name), 10, 16)
	if err != nil || n == 0 {
		return fallback
	}
	return uint16(n)
}
