// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package awake

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestProgram(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ system, desktop, want string }{
		{"darwin", "", "caffeinate"},
		{"linux", "ubuntu:GNOME", "gnome-session-inhibit"},
		{"linux", "KDE", "systemd-inhibit"},
		{"linux", "", "systemd-inhibit"},
	} {
		got := program(tc.system, tc.desktop)
		if got[0] != tc.want || !slices.Equal(got[len(got)-len(waits):], waits) {
			t.Errorf("%s %s: %s", tc.system, tc.desktop, got)
		}
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	held, err := run(waits)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.Ended():
		t.Fatal("the hold ended by itself")
	default:
	}
	held.Release()
	held.Release()
	<-held.Ended()

	if _, err := run([]string{"no-such-program-here"}); !errors.Is(err, ErrNotHere) {
		t.Errorf("a program that is not there: %v", err)
	}
	if _, err := run([]string{"sh", "-c", "echo no bus >&2; exit 3"}); err == nil || !strings.Contains(err.Error(), "no bus") {
		t.Errorf("a program that is refused: %v", err)
	}
}
