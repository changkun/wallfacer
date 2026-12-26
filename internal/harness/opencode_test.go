// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"strings"
	"testing"
)

func TestOpenCode_Launch_Basic(t *testing.T) {
	argv, stdin := launch(t, openCodeHarness{}, Request{Prompt: "do it"})
	if stdin != nil {
		t.Errorf("stdin = %v, want nil", stdin)
	}
	if argv[0] != "run" {
		t.Errorf("first arg = %q, want run", argv[0])
	}
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "--format json") {
		t.Errorf("argv must always request json: %v", argv)
	}
	if argv[len(argv)-1] != "do it" {
		t.Errorf("prompt should be last arg, got %q", argv[len(argv)-1])
	}
}

func TestOpenCode_Launch_PermissionModes(t *testing.T) {
	tests := []struct {
		name       string
		perm       Permission
		wantSubstr string
		notSubstr  string
	}{
		{"readonly", PermissionReadOnly, "--agent plan", "--dangerously-skip-permissions"},
		{"edit", PermissionEdit, "--dangerously-skip-permissions", "--agent plan"},
		{"full", PermissionFull, "--dangerously-skip-permissions", "--agent plan"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			argv, _ := launch(t, openCodeHarness{}, Request{Prompt: "x", Permission: tc.perm})
			joined := strings.Join(argv, " ")
			if !strings.Contains(joined, tc.wantSubstr) {
				t.Errorf("argv missing %q: %v", tc.wantSubstr, argv)
			}
			if strings.Contains(joined, tc.notSubstr) {
				t.Errorf("argv should not contain %q: %v", tc.notSubstr, argv)
			}
		})
	}
}

func TestOpenCode_Launch_DirModelSession(t *testing.T) {
	argv, _ := launch(t, openCodeHarness{}, Request{
		Prompt:    "task",
		Cwd:       "/work/repo",
		Model:     "anthropic/claude-sonnet-4-6",
		SessionID: "ses_99",
	})
	joined := strings.Join(argv, " ")
	for _, want := range []string{"--dir /work/repo", "--model anthropic/claude-sonnet-4-6", "--session ses_99"} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
}

func TestOpenCode_RegisteredAtInit(t *testing.T) {
	h, ok := Lookup(OpenCode)
	if !ok {
		t.Fatal("OpenCode not registered")
	}
	if h.ID() != OpenCode {
		t.Errorf("Lookup(OpenCode).ID() = %q", h.ID())
	}
}
