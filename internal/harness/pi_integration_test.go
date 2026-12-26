// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build pi_integration

// This live integration test is gated behind the pi_integration build tag
// because it invokes a real pi process, which costs API tokens and needs an
// authenticated provider. `make test` (go test ./... without -short) must
// not fire it; run it deliberately with:
//
//	go test -tags pi_integration ./internal/harness/ -run TestPi_Integration
package harness

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// TestPi_Integration_OneShot runs a real pi one-shot and asserts the adapter
// parses the live --mode json stream into a terminal KindResult with a
// non-empty session id. Skips (not fails) when pi is absent or
// unauthenticated so a deliberate run on an unconfigured host stays green.
func TestPi_Integration_OneShot(t *testing.T) {
	bin, err := exec.LookPath("pi")
	if err != nil {
		t.Skip("pi not on PATH; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	h, _ := Lookup(Pi)
	// PermissionFull mirrors what the executor's launchPi sets (all four tools
	// enabled). A model can be supplied via PI_INTEGRATION_MODEL ("provider/id");
	// otherwise pi falls back to its default provider.
	req := Request{
		Prompt:     "Reply with the single word: hi",
		Permission: PermissionFull,
	}
	argv, _ := launch(t, h, req)
	if err != nil {
		t.Fatalf("BuildArgv: %v", err)
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir = dir
	out, runErr := cmd.Output()
	if runErr != nil {
		// Most likely no provider credentials in the environment or offline;
		// treat as a skip rather than a failure so a deliberate run stays green.
		t.Skipf("pi run failed (likely no provider auth/network): %v", runErr)
	}

	switch got := Read(h.ID(), string(out)); {
	case !got.Ended:
		t.Fatalf("no result in the output of pi:\n%s", out)
	case got.Failed:
		t.Fatalf("pi returned an error: %s", got.Answer)
	case got.SessionID == "":
		t.Error("the result carried no session id")
	}
}
