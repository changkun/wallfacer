// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// TestSelectSpecSystemPrompt_MixedWorkspaces ensures a single
// non-archived spec in any mounted workspace flips the selector from
// empty to non-empty. The check is per-call, not cached.
func TestSelectSpecSystemPrompt_MixedWorkspaces(t *testing.T) {
	wsEmpty := t.TempDir()
	wsActive := t.TempDir()
	spectest.Write(t, wsActive, "specs/local/live.md", spectest.Validated)

	got := selectSpecSystemPrompt(prompts.Default, spectest.In(wsEmpty, wsActive))
	if strings.Contains(strings.ToLower(got), "clean slate") {
		t.Errorf("one active spec across any workspace should pick non-empty; got: %q", got)
	}

	// Reverse order — selection is still per-call, not workspace-order
	// dependent, so the same non-empty variant should win.
	got2 := selectSpecSystemPrompt(prompts.Default, spectest.In(wsActive, wsEmpty))
	if got != got2 {
		t.Errorf("selection should be order-insensitive; got %q vs %q", got, got2)
	}
}

// TestInstructions_AreToldOnce checks what a session is told that goes on: what it does not have,
// and what has other words now.
func TestInstructions_AreToldOnce(t *testing.T) {
	ws := t.TempDir()
	first := AboutSpecs(prompts.Default, spectest.In(ws))
	told := first.After(nil)
	if got := first.Without(told).Before("hello"); got != "hello" {
		t.Errorf("a session that knows everything is told %q", got)
	}
	begins := first.Before("hello")
	if !strings.HasPrefix(begins, "You are the agent of a chat") || !strings.Contains(begins, prompts.Default.SpecSystemEmpty()[:40]) || !strings.HasSuffix(begins, "\n\nhello") {
		t.Errorf("a session begins with %q", begins)
	}

	spectest.Write(t, ws, "specs/local/live.md", spectest.Validated)
	then := append(AboutSpecs(prompts.Default, spectest.In(ws)), Instruction{About: "project", Text: "The goal."}, Instruction{About: "notes"})
	news := then.Without(told).Before("hello")
	if want := strings.TrimSpace(prompts.Default.SpecSystemNonempty()) + "\n\nThe goal.\n\nhello"; news != want {
		t.Errorf("after the first spec and with a goal it is told %q, want %q", news, want)
	}
	if left := then.Without(then.After(told)); len(left) != 0 {
		t.Errorf("it is told %+v again", left)
	}
}

// TestAboutSpecs_NamesTheIdeasThatAreThere sends an agent only to a file that exists, at its place
// in the folder that this repository keeps its specs in.
func TestAboutSpecs_NamesTheIdeasThatAreThere(t *testing.T) {
	ws, other := t.TempDir(), t.TempDir()
	spectest.Write(t, ws, "specs/local/live.md", spectest.Validated)
	places := []spec.Place{spectest.At(ws, spec.Usual), spectest.At(other, "design/plans")}
	before := AboutSpecs(prompts.Default, places)
	if begins := before.Before("hello"); strings.Contains(begins, "ideas.md") {
		t.Errorf("without any ideas an agent is told %q", begins)
	}

	at := filepath.Join(other, "design", "plans", "ideas.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("# Ideas\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	news := AboutSpecs(prompts.Default, places).Without(before.After(nil)).Before("hello")
	if !strings.Contains(news, "are in `"+at+"`.") || strings.Contains(news, filepath.Join(ws, "specs", "ideas.md")) {
		t.Errorf("after the first idea an agent is told %q, want it to name %s alone", news, at)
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
			got := ArchivedSpecGuard(spectest.In(ws), tc.focused)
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
