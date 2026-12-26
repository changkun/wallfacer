// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build cursor_integration

// This live integration test is gated behind the cursor_integration build
// tag because it invokes a real cursor-agent process, which costs API tokens
// and needs an authenticated CLI. `make test` (go test ./... without -short)
// must not fire it; run it deliberately with:
//
//	go test -tags cursor_integration ./internal/harness/ -run TestCursor_Integration
package harness

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// TestCursor_Integration_OneShot runs a real cursor-agent one-shot and
// asserts the adapter parses the live stream into a terminal KindResult with
// a non-empty session id. Skips (not fails) when cursor-agent is absent or
// unauthenticated so a deliberate run on an unconfigured host stays green.
func TestCursor_Integration_OneShot(t *testing.T) {
	bin, err := exec.LookPath("cursor-agent")
	if err != nil {
		t.Skip("cursor-agent not on PATH; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h, _ := Lookup(Cursor)
	// PermissionFull mirrors what the executor's launchCursor sets; it emits
	// --force --trust so the run clears cursor's workspace-trust gate that
	// otherwise stops a headless invocation in a fresh directory.
	argv, _ := launch(t, h, Request{
		Prompt:     "Reply with the single word: hi",
		Permission: PermissionFull,
	})
	if err != nil {
		t.Fatalf("BuildArgv: %v", err)
	}
	// cursor-agent expects a git repo as its workspace; init an empty one.
	dir := t.TempDir()
	if gitErr := exec.CommandContext(ctx, "git", "-C", dir, "init", "-q").Run(); gitErr != nil {
		t.Skipf("git init failed: %v", gitErr)
	}
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir = dir
	out, runErr := cmd.Output()
	if runErr != nil {
		// Most likely unauthenticated (cursor-agent login) or offline; treat
		// as a skip rather than a failure so a deliberate run stays green.
		t.Skipf("cursor-agent run failed (likely no auth/network): %v", runErr)
	}

	switch got := Read(h.ID(), string(out)); {
	case !got.Ended:
		t.Fatalf("no result in the output of cursor-agent:\n%s", out)
	case got.Failed:
		t.Fatalf("cursor-agent returned an error: %s", got.Answer)
	case got.SessionID == "":
		t.Error("the result carried no session id")
	}
}
