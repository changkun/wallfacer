// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// patience is how long a test waits for a program that it has just built. A computer with much to
// do has taken more than ten seconds to start one.
const patience = time.Minute

// buildFakeAgent compiles testdata/fakeagent into a temp binary named `name`
// and returns the absolute path. The binary echoes parsed flags and env vars
// as NDJSON so tests can assert wiring without spawning a real agent.
func buildFakeAgent(t *testing.T, name string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), name)
	// The fakeagent main has a `//go:build ignore` tag so it is excluded from
	// normal builds. Passing the file path directly forces the build anyway.
	cmd := exec.Command("go", "build", "-o", bin, "testdata/fakeagent/main.go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fakeagent: %v\n%s", err, out)
	}
	return bin
}

// A program that is not there is no fault of the backend: the launch names it, and one
// that is installed later is found.
func TestAProgramThatIsNotOnThisComputer(t *testing.T) {
	bin := buildFakeAgent(t, "claude")
	t.Setenv("PATH", t.TempDir())
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Codex: "/no/such/binary"}})
	for id, want := range map[harness.ID]string{
		harness.Claude: "claude was not found in PATH",
		harness.Codex:  "there is no program at /no/such/binary, which WALLFACER_HOST_CODEX_BINARY names",
	} {
		_, err := b.Launch(t.Context(), Spec{Harness: id, Prompt: "hi", Cwd: t.TempDir()})
		if missing, ok := errors.AsType[*harness.NotInstalledError](err); !ok || missing.Error() != want {
			t.Errorf("%s: %v, want %q", id, err, want)
		}
	}

	t.Setenv("PATH", filepath.Dir(bin))
	if got := launchAndDrain(t, b, Spec{Harness: harness.Claude, Prompt: "hi", Cwd: t.TempDir()}); got["prompt"] != "hi" {
		t.Errorf("after it was installed: %v", got)
	}
}

// Codex-mode tests live in host_codex_test.go.

// launchAndDrain runs Launch with a minimal spec and returns the parsed NDJSON
// init record the fakeagent emits. Useful for asserting argv / env wiring.
func launchAndDrain(t *testing.T, b *HostBackend, spec Spec) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()

	h, err := b.Launch(ctx, spec)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	out, _ := io.ReadAll(h.Stdout())
	_, _ = io.ReadAll(h.Stderr())
	if _, err := h.Wait(); err != nil {
		t.Fatalf("wait: %v", err)
	}

	// First NDJSON line is the init record.
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	var got map[string]any
	if err := json.Unmarshal([]byte(line), &got, jsonopt.Read); err != nil {
		t.Fatalf("decode init line: %v\nline: %s\nfull: %s", err, line, out)
	}
	return got
}

func TestHostBackend_Launch_Argv(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	spec := Spec{
		Name:    "wallfacer-test-argv",
		Harness: harness.Claude,
		Prompt:  "hello world", Model: "sonnet-4-6",
		Cwd: t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)

	if got["prompt"] != "hello world" {
		t.Errorf("prompt = %q; want %q", got["prompt"], "hello world")
	}
	if got["model"] != "sonnet-4-6" {
		t.Errorf("model = %q; want %q", got["model"], "sonnet-4-6")
	}
	if got["agent"] != "claude" {
		t.Errorf("agent = %q; want %q", got["agent"], "claude")
	}
}

func TestHostBackend_Launch_EnvMerge(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	envFile := filepath.Join(t.TempDir(), ".env")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: envFile, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})
	// A=1 from file; B=2 from file but overridden by spec.Env to 3; C=4 only in spec.Env.
	if err := os.WriteFile(envFile, []byte("FAKEAGENT_A=1\nFAKEAGENT_B=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := Spec{
		Name:    "wallfacer-test-envmerge",
		Harness: harness.Claude,
		Env:     map[string]string{"FAKEAGENT_B": "3", "FAKEAGENT_C": "4"},
		Prompt:  "hi",
		Cwd:     t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)

	echo, _ := got["env_echo"].(map[string]any)
	if echo["FAKEAGENT_A"] != "1" {
		t.Errorf("A = %v; want 1", echo["FAKEAGENT_A"])
	}
	if echo["FAKEAGENT_B"] != "3" {
		t.Errorf("B = %v; want 3 (spec.Env should override env file)", echo["FAKEAGENT_B"])
	}
	if echo["FAKEAGENT_C"] != "4" {
		t.Errorf("C = %v; want 4", echo["FAKEAGENT_C"])
	}
	if got := echo["PYTHONDONTWRITEBYTECODE"]; got != "1" {
		t.Errorf("Python would leave its compiled files in the repository: PYTHONDONTWRITEBYTECODE = %v, want 1", got)
	}
}

func TestHostBackend_Launch_WorkDirIsUsed(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	wd := t.TempDir()
	// t.TempDir returns an evaluated path on darwin/linux, but symlinks under
	// /var → /private/var can still bite. Resolve once for the assertion.
	resolved, err := filepath.EvalSymlinks(wd)
	if err != nil {
		resolved = wd
	}

	spec := Spec{
		Name:    "wallfacer-test-workdir",
		Harness: harness.Claude,
		Prompt:  "hi",
		Cwd:     wd,
	}
	got := launchAndDrain(t, b, spec)
	cwd, _ := got["cwd"].(string)
	resolvedCwd, _ := filepath.EvalSymlinks(cwd)
	if resolvedCwd != resolved {
		t.Errorf("cwd = %q (resolved %q); want %q", cwd, resolvedCwd, resolved)
	}
}

func TestWhatIsNotLaunched(t *testing.T) {
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: buildFakeAgent(t, "fakeagent")}})
	for name, c := range map[string]struct {
		spec Spec
		want string
	}{
		"no harness":       {Spec{Prompt: "hi"}, `"" names no harness`},
		"an unknown one":   {Spec{Harness: "gone", Prompt: "hi"}, `"gone" names no harness`},
		"one of Wallfacer": {Spec{Harness: harness.Topos, Prompt: "hi"}, "a part of Wallfacer, whose own program was not found"},
		"no question":      {Spec{Harness: harness.Claude}, "asked nothing"},
	} {
		if _, err := b.Launch(t.Context(), c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// An agent that only answers finds nothing in its folder, also no instructions for agents, and
// leaves none behind.
func TestAnAgentWithoutToolsWorksInAnEmptyFolder(t *testing.T) {
	temporary, elsewhere := t.TempDir(), t.TempDir()
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, MaxAgents: 1, Temporary: temporary, Binaries: harness.Binaries{harness.Claude: buildFakeAgent(t, "fakeagent")}})
	spec := Spec{Name: "answer", Harness: harness.Claude, Prompt: "hi", Cwd: elsewhere, Permission: harness.PermissionNone}
	cwd, _ := launchAndDrain(t, b, spec)["cwd"].(string)
	in, err := filepath.EvalSymlinks(temporary)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := filepath.EvalSymlinks(filepath.Dir(cwd)); err != nil || got != in {
		t.Errorf("it works in %q, want a folder in %q", cwd, temporary)
	}
	if left, err := os.ReadDir(temporary); err != nil || len(left) > 0 {
		t.Errorf("it leaves %v (%v)", left, err)
	}

	// Where no folder can be made it does not start, and the next one does not wait for it.
	if err := os.RemoveAll(temporary); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Launch(t.Context(), spec); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without a folder it starts: %v", err)
	}
	spec.Permission = harness.PermissionReadOnly
	if got := launchAndDrain(t, b, spec)["cwd"]; got == nil {
		t.Error("the next agent did not start")
	}
}
