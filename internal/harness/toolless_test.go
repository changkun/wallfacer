// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"io"
	"slices"
	"strings"
	"testing"
)

// TestPermission_OfOneThatAnswers checks the command of an agent that only answers: the flags
// that take its tools away, all or all but those that read, none that lets it act without
// being asked, and the prompt on the input, where it can be as long as it has to be.
func TestPermission_OfOneThatAnswers(t *testing.T) {
	const prompt = "what was said"
	for id, want := range map[ID]struct{ none, look string }{ // by spaces, with '' for an empty argument
		Claude: {
			"-p --tools '' --strict-mcp-config --verbose --output-format stream-json --model m",
			"-p --tools Read,Grep,Glob --strict-mcp-config --verbose --output-format stream-json --model m",
		},
		Codex: {
			"exec --sandbox read-only --skip-git-repo-check --json --color never --model m --output-last-message FILE -",
			"exec --sandbox read-only --skip-git-repo-check --json --color never --model m --output-last-message FILE -",
		},
		Grok:     {"--output-format streaming-messages-json --no-auto-update --no-plan --model m --tools read_file,grep,list_dir --deny MCPTool --prompt-file PROMPT", "--output-format streaming-messages-json --no-auto-update --no-plan --model m --tools read_file,grep,list_dir --deny MCPTool --prompt-file PROMPT"},
		OpenCode: {"run --format json --model m --agent plan", "run --format json --model m --agent plan"},
		Pi:       {"-p --mode json --model m --no-tools", "-p --mode json --model m --tools Read"},
	} {
		h, ok := Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		for permission, line := range map[Permission]string{PermissionNone: want.none, PermissionLook: want.look} {
			argv, input := launch(t, h, Request{Prompt: prompt, Model: "m", Permission: permission})
			for i, a := range argv {
				if a == "" {
					argv[i] = "''"
				}
			}
			if got := strings.Join(argv, " "); got != line {
				t.Errorf("%s gets %q, want %q", id, got, line)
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
}

// TestPermissionNone_OnlyWhenAsked checks that a request without a permission
// still has the prompt among its arguments.
func TestPermissionNone_OnlyWhenAsked(t *testing.T) {
	for _, id := range []ID{Claude, Codex, OpenCode, Pi} {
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
	for permission, want := range map[Permission]bool{PermissionFull: true, PermissionReadOnly: true, PermissionLook: false, PermissionNone: false} {
		argv, _ := launch(t, h, Request{Prompt: "work", Permission: permission})
		if got := strings.Contains(strings.Join(argv, " "), `--settings {"showThinkingSummaries":true}`); got != want {
			t.Errorf("permission %v gets %q", permission, argv)
		}
	}
}

// TestNoHelpers checks that the program is told to start no agents of its own, beside what an
// agent that only reads does without.
func TestNoHelpers(t *testing.T) {
	h, _ := Lookup(Claude)
	for want, req := range map[string]Request{
		"--disallowedTools Agent,Task,Workflow":                                   {Permission: PermissionFull},
		"--disallowedTools Write,Edit,MultiEdit,NotebookEdit,Agent,Task,Workflow": {Permission: PermissionReadOnly},
	} {
		req.Prompt, req.NoHelpers = "work", true
		if argv, _ := launch(t, h, req); !strings.Contains(strings.Join(argv, " "), want) {
			t.Errorf("claude gets %q, want %s", argv, want)
		}
	}
}

// TestPermissionReadOnly checks that an agent that changes nothing has none of the tools that
// change a file.
func TestPermissionReadOnly(t *testing.T) {
	for id, want := range map[ID]string{
		Claude:   "--disallowedTools Write,Edit,MultiEdit,NotebookEdit",
		Codex:    "--sandbox read-only",
		Grok:     "--deny Edit --deny Write",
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
