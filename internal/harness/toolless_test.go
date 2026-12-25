// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// TestPermissionNone checks the command of an agent that only answers: the flags
// that take its tools away, none that lets it act without being asked, and the
// prompt on the input, where it can be as long as it has to be.
func TestPermissionNone(t *testing.T) {
	const prompt = "what was said"
	for id, want := range map[ID]struct {
		argv     string // by spaces, with '' for an empty argument
		toolless bool
	}{
		Claude:   {"-p --tools '' --strict-mcp-config --verbose --output-format stream-json --model m", true},
		Codex:    {"exec --sandbox read-only --skip-git-repo-check --json --color never --model m -", false},
		Cursor:   {"-p --output-format stream-json --sandbox enabled --model m --mode ask --trust", false},
		OpenCode: {"run --format json --model m --agent plan", false},
		Pi:       {"-p --mode json --model m --no-tools", true},
	} {
		h, ok := Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		argv, input, err := h.BuildArgv(Request{Prompt: prompt, Model: "m", Permission: PermissionNone})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		for i, a := range argv {
			if a == "" {
				argv[i] = "''"
			}
		}
		if got := strings.Join(argv, " "); got != want.argv {
			t.Errorf("%s gets %q, want %q", id, got, want.argv)
		}
		if input == nil {
			t.Errorf("%s reads no prompt", id)
			continue
		}
		if got, err := io.ReadAll(input); err != nil || string(got) != prompt {
			t.Errorf("%s reads %q, %v, want %q", id, got, err, prompt)
		}
		if h.Toolless() != want.toolless {
			t.Errorf("%s has no tools = %v, want %v", id, h.Toolless(), want.toolless)
		}
	}
	if h, _ := Lookup(Topos); !h.Toolless() {
		t.Error("topos has tools, want none")
	}
}

// TestPermissionNone_OnlyWhenAsked checks that a request without a permission
// still has the prompt among its arguments.
func TestPermissionNone_OnlyWhenAsked(t *testing.T) {
	for _, id := range []ID{Claude, Codex, Cursor, OpenCode, Pi} {
		h, _ := Lookup(id)
		argv, input, err := h.BuildArgv(Request{Prompt: "do it"})
		if err != nil || input != nil || !slices.Contains(argv, "do it") {
			t.Errorf("%s gets %q and input %v, %v", id, argv, input, err)
		}
	}
}
