// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

// pipes accepts connections that stay in memory, so that their time is the one of a bubble.
type pipes chan net.Conn

func (p pipes) Accept() (net.Conn, error) {
	if conn, open := <-p; open {
		return conn, nil
	}
	return nil, net.ErrClosed
}
func (p pipes) Close() error { close(p); return nil }
func (pipes) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080} }

// A connection that says nothing is closed, whether the head of a request never ends or
// no other request follows. Anybody in the network could keep as many open as the process
// may have files.
func TestStart_ClosesSilentConnections(t *testing.T) {
	configDir := t.TempDir()
	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(configDir, "data"), EnvFile: filepath.Join(configDir, ".env"),
	}, testFS(t), testFS(t))
	t.Cleanup(sc.Shutdown)

	synctest.Test(t, func(t *testing.T) {
		at := make(pipes)
		// The routes work with what was started outside of the bubble. The limits do not.
		srv := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: sc.Srv.ReadHeaderTimeout, IdleTimeout: sc.Srv.IdleTimeout}
		go func() { _ = srv.Serve(at) }()
		for name, sent := range map[string]string{
			"a head that does not end": "GET / HTTP/1.1\r\nHost: localhost\r\n",
			"nothing after a request":  "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n",
		} {
			conn, server := net.Pipe()
			at <- server
			if _, err := io.WriteString(conn, sent); err != nil {
				t.Fatal(err)
			}
			if err := conn.SetReadDeadline(time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			from := bufio.NewReader(conn)
			if answer, err := http.ReadResponse(from, nil); err == nil {
				_, _ = io.Copy(io.Discard, answer.Body)
			}
			if _, err := from.ReadByte(); err != io.EOF {
				t.Errorf("%s: after an hour the connection is still open (%v)", name, err)
			}
			_ = conn.Close()
		}
		_ = srv.Close()
	})
}
