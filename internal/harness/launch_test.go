// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// launch returns what the program of h is started with. The file in which codex leaves
// its last message is FILE among the arguments. A prompt that goes into a file is the input.
func launch(t *testing.T, h Harness, req Request) (argv []string, input io.Reader) {
	t.Helper()
	command, err := h.Launch(req)
	if err != nil {
		t.Fatalf("Launch of %s: %v", h.ID(), err)
	}
	if command.Report != nil {
		t.Cleanup(command.Report.Discard)
	}
	if at := slices.Index(command.Args, "--output-last-message"); at >= 0 {
		command.Args[at+1] = "FILE"
	}
	if command.File != "" {
		return append(command.Args, "PROMPT"), strings.NewReader(command.File)
	}
	return command.Args, command.Input
}

// What a harness says about itself is what the server goes by to start its program, to
// say how it is installed, and to go on with a session.
func TestWhatEveryHarnessSays(t *testing.T) {
	for id, want := range map[ID]struct {
		command string
		can     Abilities
	}{
		Claude:   {"claude", Abilities{Resume: true, Fork: true, Toolless: true, Works: true}},
		Codex:    {"codex", Abilities{Works: true}},
		Grok:     {"grok", Abilities{Resume: true, Fork: true, Works: true}},
		OpenCode: {"opencode", Abilities{Resume: true, Works: true}},
		Pi:       {"pi", Abilities{Resume: true, Toolless: true, Works: true}},
		Topos:    {"", Abilities{Resume: true, Toolless: true, Works: true}},
	} {
		h, ok := Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		p := h.Program()
		if p.Command != want.command || h.Can() != want.can {
			t.Errorf("%s: %+v, %+v, want %+v", id, p, h.Can(), want)
		}
		if p.Name == "" {
			t.Errorf("%s has no name", id)
		}
		if p.Command != "" && (p.Setting == "" || p.Install == "" && p.Page == "") {
			t.Errorf("%s does not say how it is installed, or which setting names its path: %+v", id, p)
		}
	}
}
