// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"strings"
	"testing"
)

func TestClaude_Launch_Basic(t *testing.T) {
	h := claudeHarness{}
	argv, stdin := launch(t, h, Request{Prompt: "do the thing"})
	if stdin != nil {
		t.Errorf("stdin = %v, want nil", stdin)
	}

	joined := strings.Join(argv, " ")
	mustContain := []string{
		"--dangerously-skip-permissions",
		"-p do the thing",
		"--verbose --output-format stream-json",
	}
	for _, want := range mustContain {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
}

func TestClaude_Launch_ModelResume(t *testing.T) {
	h := claudeHarness{}
	argv, _ := launch(t, h, Request{
		Prompt:    "task",
		Model:     "claude-sonnet-4-6",
		SessionID: "sess-abc",
	})

	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"--model claude-sonnet-4-6",
		"--resume sess-abc",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
}

func TestClaude_RegisteredAtInit(t *testing.T) {
	h, ok := Lookup(Claude)
	if !ok {
		t.Fatal("Claude not registered")
	}
	if h.ID() != Claude {
		t.Errorf("Lookup(Claude).ID() = %q, want %q", h.ID(), Claude)
	}
}
