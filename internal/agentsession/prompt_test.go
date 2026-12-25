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

func TestSelectSpecSystemPrompt_EmptyTree(t *testing.T) {
	ws := t.TempDir()

	got := selectSpecSystemPrompt(prompts.Default, []string{ws})
	if !strings.Contains(got, "/spec-new") {
		t.Errorf("empty-tree prompt missing /spec-new hint; got: %q", got)
	}
	if !strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("empty-tree prompt missing 'clean slate' phrase; got: %q", got)
	}
}

func TestSelectSpecSystemPrompt_NonEmptyTree(t *testing.T) {
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/local/one.md", spectest.Validated)

	got := selectSpecSystemPrompt(prompts.Default, []string{ws})
	if !strings.Contains(got, "existing") {
		t.Errorf("non-empty prompt should mention 'existing'; got: %q", got)
	}
	// Non-empty variant must NOT use the clean-slate framing.
	if strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("non-empty prompt should not include 'clean slate'; got: %q", got)
	}
}

// TestSelectSpecSystemPrompt_IgnoresArchived ensures archived specs
// don't count toward the non-empty condition. A workspace containing
// only archived specs should still activate the empty-tree prompt,
// matching the chat-first-mode spec's definition of "effectively empty".
func TestSelectSpecSystemPrompt_IgnoresArchived(t *testing.T) {
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/local/a.md", testSpecArchived)
	spectest.Write(t, ws, "specs/local/b.md", testSpecArchived)

	got := selectSpecSystemPrompt(prompts.Default, []string{ws})
	if !strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("archived-only tree should select empty variant; got: %q", got)
	}
}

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

// TestAssemblePrompt_PrependsEmptyVariant verifies that a turn
// against an empty spec tree gets the empty-variant spec prompt
// stitched on top of the user message.
func TestAssemblePrompt_PrependsEmptyVariant(t *testing.T) {
	ws := t.TempDir()
	base := "USER MESSAGE"

	got := AssemblePrompt(prompts.Default, []string{ws}, "", base)

	if !strings.HasSuffix(got, base) {
		t.Errorf("user message must remain as the suffix; got: %q", got)
	}
	if !strings.Contains(got, "/spec-new") {
		t.Errorf("empty-variant prompt must mention /spec-new; got: %q", got)
	}
	// No focused-archived spec → archivedSpecGuard contributes nothing,
	// so the prompt is just [spec_system_empty][\n\n][base].
	if !strings.HasPrefix(got, prompts.Default.SpecSystemEmpty()) {
		t.Errorf("spec_system_empty must wrap the turn from the outside; got prefix: %q", got[:min(120, len(got))])
	}
}

// TestAssemblePrompt_PrependsNonemptyVariant verifies that the
// presence of a non-archived spec flips the prompt to the non-empty
// variant — still wrapping the user base.
func TestAssemblePrompt_PrependsNonemptyVariant(t *testing.T) {
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/local/live.md", spectest.Validated)
	base := "USER MESSAGE"

	got := AssemblePrompt(prompts.Default, []string{ws}, "", base)

	if !strings.HasSuffix(got, base) {
		t.Errorf("user message must remain as the suffix; got: %q", got)
	}
	if !strings.HasPrefix(got, prompts.Default.SpecSystemNonempty()) {
		t.Errorf("spec_system_nonempty must wrap the turn from the outside; got prefix: %q", got[:min(120, len(got))])
	}
	if strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("non-empty prompt must not include 'clean slate'; got: %q", got)
	}
}

// TestAssemblePrompt_GuardSitsBetween verifies the layered
// ordering when both layers contribute:
//
//	[spec_system_*][archivedSpecGuard][user prompt]
//
// The guard rail must be closer to the base than the system prompt is.
func TestAssemblePrompt_GuardSitsBetween(t *testing.T) {
	ws := t.TempDir()
	// Drop one archived spec so the focused-spec guard fires AND the
	// tree counts as "effectively empty" (archived specs don't count).
	spectest.Write(t, ws, "specs/local/dead.md", testSpecArchived)
	base := "USER MESSAGE"

	got := AssemblePrompt(prompts.Default, []string{ws}, "specs/local/dead.md", base)

	systemIdx := strings.Index(got, prompts.Default.SpecSystemEmpty())
	guardIdx := strings.Index(got, "This spec is archived")
	baseIdx := strings.Index(got, base)
	if systemIdx == -1 {
		t.Fatalf("spec_system_empty missing; got: %q", got)
	}
	if guardIdx == -1 {
		t.Fatalf("archivedSpecGuard missing; got: %q", got)
	}
	if baseIdx == -1 {
		t.Fatalf("base message missing; got: %q", got)
	}
	if systemIdx >= guardIdx || guardIdx >= baseIdx {
		t.Errorf("layer order must be system < guard < base; got system=%d guard=%d base=%d",
			systemIdx, guardIdx, baseIdx)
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
			got := archivedSpecGuard([]string{ws}, tc.focused)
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
