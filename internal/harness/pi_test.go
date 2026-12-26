// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"strings"
	"testing"
)

func TestPi_Launch_Basic(t *testing.T) {
	argv, stdin := launch(t, piHarness{}, Request{Prompt: "list files"})
	if stdin != nil {
		t.Errorf("stdin = %v, want nil", stdin)
	}
	joined := strings.Join(argv, " ")
	for _, want := range []string{"-p", "--mode json"} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
	// -p is a boolean flag; the prompt is the final positional arg, not the
	// value of -p.
	if argv[len(argv)-1] != "list files" {
		t.Errorf("prompt should be the final positional arg; got %v", argv)
	}
	// The zero-value Permission is ReadOnly, which maps to --tools Read. The
	// executor raises this to a writable permission for real task runs.
	if !strings.Contains(joined, "--tools Read") {
		t.Errorf("zero-value (ReadOnly) permission should set --tools Read: %v", argv)
	}
}

func TestPi_Launch_ProviderModelSplit(t *testing.T) {
	argv, _ := launch(t, piHarness{}, Request{
		Prompt: "x",
		Model:  "anthropic/claude-sonnet-4-6",
	})
	joined := strings.Join(argv, " ")
	// A "provider/model" string splits into the two-flag form.
	if !strings.Contains(joined, "--provider anthropic") {
		t.Errorf("provider not split out: %v", argv)
	}
	if !strings.Contains(joined, "--model claude-sonnet-4-6") {
		t.Errorf("model not split out: %v", argv)
	}
}

func TestPi_Launch_BareModelNoProvider(t *testing.T) {
	argv, _ := launch(t, piHarness{}, Request{Prompt: "x", Model: "gemini-2.5-pro"})
	joined := strings.Join(argv, " ")
	// No "/" ⇒ pass --model alone and let pi resolve the provider.
	if !strings.Contains(joined, "--model gemini-2.5-pro") {
		t.Errorf("bare model not passed: %v", argv)
	}
	if strings.Contains(joined, "--provider") {
		t.Errorf("bare model must not emit --provider: %v", argv)
	}
}

func TestPi_Launch_Resume(t *testing.T) {
	argv, _ := launch(t, piHarness{}, Request{Prompt: "x", SessionID: "sess-42"})
	if !strings.Contains(strings.Join(argv, " "), "--session sess-42") {
		t.Errorf("argv missing --session sess-42: %v", argv)
	}
}

func TestPi_Launch_PermissionEdit(t *testing.T) {
	argv, _ := launch(t, piHarness{}, Request{Prompt: "x", Permission: PermissionEdit})
	if !strings.Contains(strings.Join(argv, " "), "--tools Read,Write,Edit") {
		t.Errorf("Edit should set --tools Read,Write,Edit: %v", argv)
	}
}

func TestPi_Launch_PermissionFull(t *testing.T) {
	argv, _ := launch(t, piHarness{}, Request{Prompt: "x", Permission: PermissionFull})
	if strings.Contains(strings.Join(argv, " "), "--tools") {
		t.Errorf("Full should omit --tools (all default tools enabled): %v", argv)
	}
}

func TestPi_RegisteredAtInit(t *testing.T) {
	h, ok := Lookup(Pi)
	if !ok {
		t.Fatal("Pi not registered")
	}
	if h.ID() != Pi {
		t.Errorf("Lookup(Pi).ID() = %q", h.ID())
	}
}
