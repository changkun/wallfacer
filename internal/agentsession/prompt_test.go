// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"os"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// testSpecArchived mirrors spectest.Validated but with status=archived so
// the spec-system-prompt selector can distinguish active from
// archived specs without pulling in the spec-transition flow.
const testSpecArchived = `---
title: Archived Spec
status: archived
depends_on: []
affects: []
effort: small
created: 2026-01-01
updated: 2026-01-01
author: test
dispatched_task_id: null
---

# Archived Spec
`

// TestSelectSpecSystemPrompt_MixedWorkspaces ensures a single
// non-archived spec in any mounted workspace flips the selector from
// empty to non-empty. The check is per-call, not cached.
func TestSelectSpecSystemPrompt_MixedWorkspaces(t *testing.T) {
	wsEmpty := t.TempDir()
	wsActive := t.TempDir()
	spectest.Write(t, wsActive, "specs/local/live.md", spectest.Validated)

	got := selectSpecSystemPrompt(prompts.Default, []string{wsEmpty, wsActive})
	if strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("one active spec across any workspace should pick non-empty; got: %q", got)
	}

	// Reverse order — selection is still per-call, not workspace-order
	// dependent, so the same non-empty variant should win.
	got2 := selectSpecSystemPrompt(prompts.Default, []string{wsActive, wsEmpty})
	if got != got2 {
		t.Errorf("selection should be order-insensitive; got %q vs %q", got, got2)
	}
}

// TestInstructions_AreToldOnce checks what a session is told that goes on: what it does not have,
// and what has other words now.
func TestInstructions_AreToldOnce(t *testing.T) {
	ws := t.TempDir()
	first := AboutSpecs(prompts.Default, []string{ws})
	told := first.After(nil)
	if got := first.Without(told).Before("hello"); got != "hello" {
		t.Errorf("a session that knows everything is told %q", got)
	}
	begins := first.Before("hello")
	if !strings.HasPrefix(begins, "You are the agent of a chat") || !strings.Contains(begins, prompts.Default.SpecSystemEmpty()[:40]) || !strings.HasSuffix(begins, "\n\nhello") {
		t.Errorf("a session begins with %q", begins)
	}

	spectest.Write(t, ws, "specs/local/live.md", spectest.Validated)
	then := append(AboutSpecs(prompts.Default, []string{ws}), Instruction{About: "project", Text: "The goal."}, Instruction{About: "notes"})
	news := then.Without(told).Before("hello")
	if want := strings.TrimSpace(prompts.Default.SpecSystemNonempty()) + "\n\nThe goal.\n\nhello"; news != want {
		t.Errorf("after the first spec and with a goal it is told %q, want %q", news, want)
	}
	if left := then.Without(then.After(told)); len(left) != 0 {
		t.Errorf("it is told %+v again", left)
	}
}

func TestArchivedSpecGuard(t *testing.T) {
	ws := t.TempDir()

	// Helper: write a spec file with a given status.
	write := func(rel, status string) {
		t.Helper()
		body := "---\n" +
			"title: T\n" +
			"status: " + status + "\n" +
			"depends_on: []\n" +
			"affects: []\n" +
			"effort: small\n" +
			"created: 2026-01-01\n" +
			"updated: 2026-01-01\n" +
			"author: t\n" +
			"dispatched_task_id: null\n" +
			"---\n\n# T\n\nBody.\n"
		abs := ws + "/" + rel
		if err := os.MkdirAll(ws+"/specs/local", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("specs/local/arch.md", "archived")
	write("specs/local/live.md", "validated")

	tests := []struct {
		name    string
		focused string
		want    bool // whether guard should be non-empty
	}{
		{"archived spec yields guard", "specs/local/arch.md", true},
		{"validated spec yields no guard", "specs/local/live.md", false},
		{"empty path yields no guard", "", false},
		{"missing path yields no guard", "specs/local/missing.md", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ArchivedSpecGuard([]string{ws}, tc.focused)
			if tc.want && got == "" {
				t.Errorf("expected non-empty guard for %q, got empty", tc.focused)
			}
			if !tc.want && got != "" {
				t.Errorf("expected empty guard for %q, got %q", tc.focused, got)
			}
			if tc.want && !strings.Contains(got, "archived") {
				t.Errorf("guard should mention 'archived', got %q", got)
			}
			if tc.want && !strings.Contains(got, "unarchive") {
				t.Errorf("guard should instruct to unarchive, got %q", got)
			}
		})
	}
}
