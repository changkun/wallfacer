// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// buildFakePi compiles testdata/fakepi into a temp binary and returns its
// path. The binary scans pi argv loosely and echoes the prompt and the
// --tools allowlist, so tests can assert executor wiring.
func buildFakePi(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pi")
	cmd := exec.Command("go", "build", "-o", bin, "testdata/fakepi/main.go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fakepi: %v\n%s", err, out)
	}
	return bin
}

// launchPiAndDrain runs Launch for pi, drains both streams, and returns
// (all NDJSON records, final record).
func launchPiAndDrain(t *testing.T, b *HostBackend, spec Spec) ([]map[string]any, map[string]any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	h, err := b.Launch(ctx, spec)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}

	var wg sync.WaitGroup
	var stdoutBytes []byte
	wg.Add(2)
	go func() {
		defer wg.Done()
		stdoutBytes, _ = io.ReadAll(h.Stdout())
	}()
	go func() {
		defer wg.Done()
		_, _ = io.ReadAll(h.Stderr())
	}()
	// Drain to EOF before Wait, matching the runner (agent.go): cmd.Wait
	// closes the StdoutPipe, so waiting before the drain finishes can
	// truncate the read.
	wg.Wait()
	if _, err := h.Wait(); err != nil {
		t.Fatalf("wait: %v", err)
	}

	var lines []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(string(stdoutBytes)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m, jsonopt.Read); err != nil {
			continue
		}
		lines = append(lines, m)
	}
	if len(lines) == 0 {
		t.Fatalf("no NDJSON lines in stdout: %q", stdoutBytes)
	}
	return lines, lines[len(lines)-1]
}

// TestHostBackend_LaunchPi_HasItsTools verifies that pi gets the permission of the
// launch: with the full one no --tools keeps it from an edit.
func TestHostBackend_LaunchPi_HasItsTools(t *testing.T) {
	bin := buildFakePi(t)
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Pi: bin}})

	spec := Spec{
		Name:    "wallfacer-pi-force",
		Harness: harness.Pi,
		Prompt:  "do the thing", Permission: harness.PermissionFull,
		Cwd: t.TempDir(),
	}
	_, final := launchPiAndDrain(t, b, spec)

	if tools, _ := final["tools"].(string); tools != "" {
		t.Errorf("pi launch restricted tools to %q; Full permission should omit --tools so edits are allowed", tools)
	}
	if res, _ := final["result"].(string); !strings.Contains(res, "do the thing") {
		t.Errorf("result should echo prompt; got %q", res)
	}
}

// TestHostBackend_LaunchPi_UnresolvedBinary verifies a clear error when the
// pi binary is unresolved.
func TestHostBackend_LaunchPi_UnresolvedBinary(t *testing.T) {
	b := NewHostBackend(HostBackendConfig{Binaries: harness.Binaries{harness.Pi: "/no/such/pi"}})
	_, lerr := b.Launch(context.Background(), Spec{
		Name:    "wallfacer-pi-missing",
		Harness: harness.Pi,
		Prompt:  "x",
		Cwd:     t.TempDir(),
	})
	if lerr == nil || !strings.Contains(lerr.Error(), "pi") {
		t.Errorf("expected unresolved pi error, got: %v", lerr)
	}
}
