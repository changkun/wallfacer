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
		argv string // by spaces, with '' for an empty argument
	}{
		Claude:   {"-p --tools '' --strict-mcp-config --verbose --output-format stream-json --model m"},
		Codex:    {"exec --sandbox read-only --skip-git-repo-check --json --color never --model m --output-last-message FILE -"},
		Cursor:   {"-p --output-format stream-json --sandbox enabled --model m --mode ask --trust"},
		OpenCode: {"run --format json --model m --agent plan"},
		Pi:       {"-p --mode json --model m --no-tools"},
	} {
		h, ok := Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		argv, input := launch(t, h, Request{Prompt: prompt, Model: "m", Permission: PermissionNone})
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
	}
}

// TestPermissionNone_OnlyWhenAsked checks that a request without a permission
// still has the prompt among its arguments.
func TestPermissionNone_OnlyWhenAsked(t *testing.T) {
	for _, id := range []ID{Claude, Codex, Cursor, OpenCode, Pi} {
		h, _ := Lookup(id)
		if argv, input := launch(t, h, Request{Prompt: "do it"}); input != nil || !slices.Contains(argv, "do it") {
			t.Errorf("%s gets %q and input %v", id, argv, input)
		}
	}
}

// TestClaude_ThoughtsAreWritten checks that the program is asked for the text of what the agent
// thinks, which it leaves out otherwise, and not where nobody reads it.
func TestClaude_ThoughtsAreWritten(t *testing.T) {
	h, _ := Lookup(Claude)
	for permission, want := range map[Permission]bool{PermissionFull: true, PermissionReadOnly: true, PermissionNone: false} {
		argv, _ := launch(t, h, Request{Prompt: "work", Permission: permission})
		if got := strings.Contains(strings.Join(argv, " "), `--settings {"showThinkingSummaries":true}`); got != want {
			t.Errorf("permission %v gets %q", permission, argv)
		}
	}
}

// TestPermissionReadOnly checks that an agent that only looks has none of the tools that
// change a file.
func TestPermissionReadOnly(t *testing.T) {
	for id, want := range map[ID]string{
		Claude:   "--disallowedTools Write,Edit,MultiEdit,NotebookEdit",
		Codex:    "--sandbox read-only",
		Cursor:   "--mode plan",
		OpenCode: "--agent plan",
		Pi:       "--tools Read",
	} {
		h, _ := Lookup(id)
		looks, _ := launch(t, h, Request{Prompt: "look", Permission: PermissionReadOnly})
		works, _ := launch(t, h, Request{Prompt: "work", Permission: PermissionFull})
		if !strings.Contains(strings.Join(looks, " "), want) || strings.Contains(strings.Join(works, " "), want) {
			t.Errorf("%s gets %q to look and %q to work, want %q only in the first", id, looks, works, want)
		}
	}
}
