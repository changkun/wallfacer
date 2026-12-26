// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"strings"
	"testing"
)

func TestCursor_Launch_Basic(t *testing.T) {
	argv, stdin := launch(t, cursorHarness{}, Request{Prompt: "list files"})
	if stdin != nil {
		t.Errorf("stdin = %v, want nil", stdin)
	}
	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"-p list files",
		"--output-format stream-json",
		"--sandbox enabled",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
}

func TestCursor_Launch_WorkspaceModelResume(t *testing.T) {
	argv, _ := launch(t, cursorHarness{}, Request{
		Prompt:    "task",
		Cwd:       "/work/dir",
		Model:     "composer",
		SessionID: "sess-42",
	})
	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"--workspace /work/dir",
		"--model composer",
		"--resume sess-42",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
}

func TestCursor_Launch_PermissionFull(t *testing.T) {
	argv, _ := launch(t, cursorHarness{}, Request{Prompt: "x", Permission: PermissionFull})
	joined := strings.Join(argv, " ")
	for _, want := range []string{"--force", "--trust", "--approve-mcps"} {
		if !strings.Contains(joined, want) {
			t.Errorf("Full permission argv missing %q: %v", want, argv)
		}
	}
	if strings.Contains(joined, "--mode") {
		t.Errorf("Full permission should not set --mode: %v", argv)
	}
}

func TestCursor_Launch_PermissionEdit(t *testing.T) {
	argv, _ := launch(t, cursorHarness{}, Request{Prompt: "x", Permission: PermissionEdit})
	joined := strings.Join(argv, " ")
	// Edit must still inject --force; without it cursor only proposes edits.
	if !strings.Contains(joined, "--mode agent") {
		t.Errorf("Edit permission should set --mode agent: %v", argv)
	}
	if !strings.Contains(joined, "--force") {
		t.Errorf("Edit permission must inject --force for headless writes: %v", argv)
	}
}

func TestCursor_Launch_PermissionReadOnly(t *testing.T) {
	argv, _ := launch(t, cursorHarness{}, Request{Prompt: "x", Permission: PermissionReadOnly})
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "--mode plan") {
		t.Errorf("ReadOnly permission should set --mode plan: %v", argv)
	}
	if strings.Contains(joined, "--force") {
		t.Errorf("ReadOnly permission must not inject --force: %v", argv)
	}
}

func TestCursor_Launch_NoMCPConfigWhenEmpty(t *testing.T) {
	argv, _ := launch(t, cursorHarness{}, Request{Prompt: "x"})
	if strings.Contains(strings.Join(argv, " "), "--mcp-config") {
		t.Errorf("no MCP servers should mean no --mcp-config: %v", argv)
	}
}

func TestCursor_RegisteredAtInit(t *testing.T) {
	h, ok := Lookup(Cursor)
	if !ok {
		t.Fatal("Cursor not registered")
	}
	if h.ID() != Cursor {
		t.Errorf("Lookup(Cursor).ID() = %q", h.ID())
	}
}
