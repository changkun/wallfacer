// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build unix

package googletest_test

import (
	"cmp"
	"net"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
)

// TestServer_GoAway checks that no connection is possible afterwards, although a program that is
// about to start has the socket of the server for a moment longer. On Windows no program gets a
// socket by being started.
func TestServer_GoAway(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	program, err := g.Listener.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	reached := make(chan error)
	go func() {
		err := awaitConnection(program)
		_ = program.Close() // it runs now, and has the socket no more
		reached <- err
	}()
	g.GoAway(t)
	if conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", g.Listener.Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("the server still takes connections")
	}
	_ = program.Close() // ends the wait, if nobody has reached it
	if err := <-reached; err != nil {
		t.Errorf("GoAway has not tried to reach the server: %v", err)
	}
}

// awaitConnection returns when somebody has connected to a socket, and ends that connection. A
// [net.FileListener] would make the socket blocking for a moment, also for the server, which
// could then wait in the system for a connection and never close.
func awaitConnection(socket syscall.Conn) error {
	raw, err := socket.SyscallConn()
	if err != nil {
		return err
	}
	var failed error
	err = raw.Read(func(fd uintptr) bool {
		var conn int
		for {
			conn, _, failed = syscall.Accept(int(fd))
			if failed != syscall.EINTR && failed != syscall.ECONNABORTED {
				break
			}
		}
		if failed == nil {
			failed = syscall.Close(conn)
		}
		return failed != syscall.EAGAIN
	})
	return cmp.Or(err, failed)
}
