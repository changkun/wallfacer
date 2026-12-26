// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"slices"
	"strings"
	"testing"
)

func TestCodex_Launch_Basic(t *testing.T) {
	h := codexHarness{}
	argv, stdin := launch(t, h, Request{Prompt: "do it", Permission: PermissionFull})
	if stdin != nil {
		t.Errorf("stdin = %v, want nil", stdin)
	}

	if argv[0] != "exec" {
		t.Errorf("first arg = %q, want exec", argv[0])
	}

	joined := strings.Join(argv, " ")
	mustContain := []string{
		"--sandbox workspace-write",
		"--skip-git-repo-check",
		"--json",
		"--color never",
	}
	for _, want := range mustContain {
		if !strings.Contains(joined, want) {
			t.Errorf("argv missing %q: %v", want, argv)
		}
	}
	if argv[len(argv)-1] != "do it" {
		t.Errorf("prompt should be last arg, got %q", argv[len(argv)-1])
	}
}

// The version 0.180 of codex ends with an error when it gets an option that it
// does not know, such as --full-auto, which earlier versions had.
func TestCodex_Launch_OnlyKnownOptions(t *testing.T) {
	argv, _ := launch(t, codexHarness{}, Request{Prompt: "do it", Model: "gpt-5", Writable: []string{"/tasks/a"}})
	known := []string{"--sandbox", "--skip-git-repo-check", "--json", "--color", "--add-dir", "--model", "--output-last-message"}
	for _, arg := range argv {
		if strings.HasPrefix(arg, "-") && !slices.Contains(known, arg) {
			t.Errorf("codex exec does not know %s", arg)
		}
	}
	if joined := strings.Join(argv, " "); !strings.Contains(joined, "--add-dir /tasks/a") {
		t.Errorf("argv = %s, want the folder that the agent may write into", joined)
	}
}

func TestCodex_Launch_Model(t *testing.T) {
	argv, _ := launch(t, codexHarness{}, Request{
		Prompt: "task",
		Model:  "gpt-5",
	})

	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "--model gpt-5") {
		t.Errorf("argv missing model: %v", argv)
	}
	if !strings.Contains(argv[len(argv)-1], "task") {
		t.Errorf("prompt body should be present; got %q", argv[len(argv)-1])
	}
}

func TestCodex_Launch_IgnoresSessionID(t *testing.T) {
	argv, _ := launch(t, codexHarness{}, Request{
		Prompt:    "x",
		SessionID: "ignored",
	})
	joined := strings.Join(argv, " ")
	if strings.Contains(joined, "ignored") || strings.Contains(joined, "--resume") {
		t.Errorf("codex should not honor SessionID: %v", argv)
	}
}

func TestCodex_RegisteredAtInit(t *testing.T) {
	h, ok := Lookup(Codex)
	if !ok {
		t.Fatal("Codex not registered")
	}
	if h.ID() != Codex {
		t.Errorf("Lookup(Codex).ID() = %q", h.ID())
	}
}
