// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package googletest_test

import (
	"net"
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
)

// TestServer_GoAway checks that no connection is possible afterwards, although a program that is
// about to start has the socket of the server for a moment longer.
func TestServer_GoAway(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a program gets no socket there that it is not given, and two copies of one can wait for each other for good")
	}
	t.Parallel()
	g := googletest.New(t)
	file, err := g.Listener.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	program, err := net.FileListener(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if conn, err := program.Accept(); err == nil { // the server has closed, and somebody has reached it
			_ = conn.Close()
		}
		_ = program.Close()
	}()
	g.GoAway(t)
	if conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", g.Listener.Addr().String()); err == nil {
		_ = conn.Close()
		t.Error("the server still takes connections")
	}
	<-ended
}
