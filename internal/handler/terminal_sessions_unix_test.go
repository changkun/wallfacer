// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package handler_test

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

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
	testwait.For(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) })
}
