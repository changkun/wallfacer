// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler_test

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/coder/websocket"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// terminal is the browser's side of a terminal connection.
type terminal struct {
	conn *websocket.Conn
	ctx  context.Context
}

type terminalReply struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	Session  string `json:"session"`
	Sessions []struct {
		ID     string `json:"id"`
		Active bool   `json:"active"`
	} `json:"sessions"`
}

func openTerminal(t *testing.T, a *api) terminal {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
	srv := httptest.NewServer(a.mux)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	t.Cleanup(cancel)
	conn, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+a.address("/terminal/ws?cols=wide&rows=-1"), nil)
	must(t, err)
	if resp.Body != nil {
		t.Cleanup(func() { _ = resp.Body.Close() })
	}
	t.Cleanup(func() { _ = conn.CloseNow() })
	return terminal{conn: conn, ctx: ctx}
}

func (c terminal) send(t *testing.T, msg map[string]any) {
	t.Helper()
	must(t, c.conn.Write(c.ctx, websocket.MessageText, []byte(toJSON(t, msg))))
}

// next returns the next message of the given type, past everything else.
func (c terminal) next(t *testing.T, kind string) terminalReply {
	t.Helper()
	for {
		typ, data, err := c.conn.Read(c.ctx)
		if err != nil {
			t.Fatalf("waiting for %q: %v", kind, err)
		}
		var msg terminalReply
		if typ == websocket.MessageText && json.Unmarshal(data, &msg, jsonopt.Read) == nil && msg.Type == kind {
			return msg
		}
	}
}

// output waits until the shell has written the text.
func (c terminal) output(t *testing.T, want string) {
	t.Helper()
	var seen strings.Builder
	for !strings.Contains(seen.String(), want) {
		typ, data, err := c.conn.Read(c.ctx)
		if err != nil {
			t.Fatalf("waiting for %q after %q: %v", want, seen.String(), err)
		}
		if typ == websocket.MessageBinary {
			seen.Write(data)
		}
	}
}

func (c terminal) run(t *testing.T, command string) {
	t.Helper()
	c.send(t, map[string]any{"type": "input", "data": base64.StdEncoding.EncodeToString([]byte(command + "\n"))})
}

// leave ends the last shell, after which the server closes the connection.
func (c terminal) leave(t *testing.T) {
	t.Helper()
	c.run(t, "exit")
	for {
		if _, _, err := c.conn.Read(c.ctx); err != nil {
			if c.ctx.Err() != nil {
				t.Error("the connection stays open after the last shell has ended")
			}
			return
		}
	}
}

// When the shell in front ends or is closed, the one left over takes its place.
func TestTerminalSession_AnotherShellTakesOver(t *testing.T) {
	for _, end := range []string{"closed", "exited"} {
		t.Run(end, func(t *testing.T) {
			a := newAPI(t, t.TempDir())
			c := openTerminal(t, a)
			first := c.next(t, "sessions").Sessions[0].ID
			c.send(t, map[string]any{"type": "create_session"})
			second := c.next(t, "session_created").Session

			if end == "closed" {
				c.send(t, map[string]any{"type": "close_session", "session": second})
				c.next(t, "session_closed")
				list := c.next(t, "sessions").Sessions
				if len(list) != 1 || list[0].ID != first || !list[0].Active {
					t.Errorf("sessions = %+v, want only the first and active", list)
				}
			} else {
				c.run(t, "exit")
				if got := c.next(t, "session_exited").Session; got != second {
					t.Errorf("exited session = %s, want %s", got, second)
				}
			}
			c.run(t, "echo $((40+2))ok")
			c.output(t, "42ok")
			c.leave(t)
		})
	}
}

// The neighbour takes over, and the client learns which one it is before it
// gets any output of it.
func TestTerminalSession_NeighbourTakesOver(t *testing.T) {
	a := newAPI(t, t.TempDir())
	c := openTerminal(t, a)
	ids := []string{c.next(t, "sessions").Sessions[0].ID}
	for range 3 {
		c.send(t, map[string]any{"type": "create_session"})
		ids = append(ids, c.next(t, "session_created").Session)
		c.next(t, "sessions")
	}
	c.send(t, map[string]any{"type": "switch_session", "session": ids[2]})
	c.next(t, "sessions")

	c.run(t, "exit")
	c.next(t, "session_exited")
	var got []string
	for _, s := range c.next(t, "sessions").Sessions {
		got = append(got, s.ID)
		if s.Active != (s.ID == ids[1]) {
			t.Errorf("session %s active = %v, want only the one opened before the ended one", s.ID, s.Active)
		}
	}
	if want := []string{ids[0], ids[1], ids[3]}; !slices.Equal(got, want) {
		t.Errorf("sessions = %v, want %v", got, want)
	}
	c.send(t, map[string]any{"type": "close_session", "session": ids[0]})
	c.send(t, map[string]any{"type": "close_session", "session": ids[3]})
	c.leave(t)
}

// Messages that make no sense are passed over and the shell goes on.
func TestTerminalSession_SurvivesBrokenMessages(t *testing.T) {
	a := newAPI(t, t.TempDir())
	c := openTerminal(t, a)
	must(t, c.conn.Write(c.ctx, websocket.MessageBinary, []byte("raw")))
	must(t, c.conn.Write(c.ctx, websocket.MessageText, []byte("{")))
	c.send(t, map[string]any{"type": "input", "data": "%%%"})
	for _, request := range []string{"close_session", "switch_session"} {
		c.send(t, map[string]any{"type": request, "session": `no"ne`})
		if got := c.next(t, "error").Data; got != `session not found: no"ne` {
			t.Errorf("%s: error = %q", request, got)
		}
	}
	c.run(t, "echo $((40+2))ok")
	c.output(t, "42ok")
	c.leave(t)
}

// A shell that has nothing to say ends when its window is closed.
func TestTerminalSession_EndsWithItsWindow(t *testing.T) {
	a := newAPI(t, t.TempDir())
	c := openTerminal(t, a)
	c.run(t, "echo pid=$$=")
	var seen strings.Builder
	pid := 0
	for pid == 0 {
		_, data, err := c.conn.Read(c.ctx)
		must(t, err)
		seen.Write(data)
		if m := regexp.MustCompile(`pid=(\d+)=`).FindStringSubmatch(seen.String()); m != nil {
			pid, err = strconv.Atoi(m[1])
			must(t, err)
		}
	}
	c.run(t, "PS1=; echo $((40+2))quiet; exec sleep 1000")
	c.output(t, "42quiet")
	must(t, c.conn.CloseNow())
	waittest.For(t, waitLimit, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
}
