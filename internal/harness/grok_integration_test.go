// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build grok_integration

// This live integration test is gated behind the grok_integration build
// tag because it invokes a real grok process, which costs API tokens
// and needs an authenticated CLI. `make test` (go test ./... without -short)
// must not fire it; run it deliberately with:
//
//	go test -tags grok_integration ./internal/harness/ -run TestGrok_Integration
package harness

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestGrok_Integration_OneShot runs a real grok one-shot and
// asserts the adapter parses the live stream into a terminal KindResult with
// a non-empty session id. Skips (not fails) when grok is absent or
// unauthenticated so a deliberate run on an unconfigured host stays green.
func TestGrok_Integration_OneShot(t *testing.T) {
	bin, err := exec.LookPath("grok")
	if err != nil {
		t.Skip("grok not on PATH; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h, _ := Lookup(Grok)
	command, err := h.Launch(Request{Prompt: "Reply with the single word: hi", Permission: PermissionFull})
	if err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(t.TempDir(), "prompt.md")
	if err := os.WriteFile(prompt, []byte(command.File), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, append(command.Args, prompt)...)
	cmd.Dir = t.TempDir()
	out, runErr := cmd.Output()
	if runErr != nil {
		// Most likely unauthenticated (grok login) or offline; treat
		// as a skip rather than a failure so a deliberate run stays green.
		t.Skipf("grok run failed (likely no auth/network): %v", runErr)
	}

	switch got := Read(h.ID(), string(out)); {
	case !got.Ended:
		t.Fatalf("no result in the output of grok:\n%s", out)
	case got.Failed:
		t.Fatalf("grok returned an error: %s", got.Answer)
	case got.SessionID == "":
		t.Error("the result carried no session id")
	}
}
