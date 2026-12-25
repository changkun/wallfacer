// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package ansi

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/pty"
)

func TestColourFor_InATerminal(t *testing.T) {
	master, terminal, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close() }()
	defer func() { _ = terminal.Close() }()
	tests := []struct {
		term, noColor    string
		colour, terminal bool
	}{
		{term: "xterm-256color", colour: true, terminal: true},
		{term: "xterm-256color", noColor: "1", terminal: true},
		{term: "dumb"},
	}
	for _, tt := range tests {
		t.Setenv("TERM", tt.term)
		t.Setenv("NO_COLOR", tt.noColor)
		if got := ColourFor(terminal); bool(got) != tt.colour {
			t.Errorf("TERM=%s NO_COLOR=%s: colour %v", tt.term, tt.noColor, got)
		}
		if got := Terminal(terminal); got != tt.terminal {
			t.Errorf("TERM=%s NO_COLOR=%s: terminal %v", tt.term, tt.noColor, got)
		}
	}
}
