// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"context"
	"encoding/json/v2"
	"errors"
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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

// TestHostBackend_Launch_NoFastPrompt locks the WALLFACER_SANDBOX_FAST removal
// at the executor altitude: a plain claude launch must pass no
// --append-system-prompt at all.
func TestHostBackend_Launch_NoFastPrompt(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	spec := Spec{
		Name:    "wallfacer-test-nofast",
		Harness: harness.Claude,
		Prompt:  "hi",
		Cwd:     t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)
	if got["append"] != "" {
		t.Errorf("plain launch must not append a system prompt; got append=%q", got["append"])
	}
}

func TestHostBackend_Launch_ResumeFlag(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	spec := Spec{
		Name:    "wallfacer-test-resume",
		Harness: harness.Claude,
		Prompt:  "continue", SessionID: "sess-42",
		Cwd: t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)
	if got["resume"] != "sess-42" {
		t.Errorf("resume = %q; want sess-42", got["resume"])
	}
}

func TestHostBackend_Launch_EnvMerge(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	envFile := filepath.Join(t.TempDir(), ".env")
	// A=1 from file; B=2 from file but overridden by spec.Env to 3; C=4 only in spec.Env.
	if err := os.WriteFile(envFile, []byte("FAKEAGENT_A=1\nFAKEAGENT_B=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := Spec{
		Name:    "wallfacer-test-envmerge",
		Harness: harness.Claude,
		EnvFile: envFile,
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

func TestHostBackend_Launch_RejectsContainerPath(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	spec := Spec{
		Name:    "wallfacer-test-reject",
		Harness: harness.Claude,
		Prompt:  "hi",
		Cwd:     "/workspace/myrepo",
	}
	_, err := b.Launch(context.Background(), spec)
	if err == nil {
		t.Fatal("expected an error for the path of a container")
	}
	if !strings.Contains(err.Error(), "path in a container") {
		t.Errorf("error should mention the container; got: %v", err)
	}
}

func TestWhatIsNotLaunched(t *testing.T) {
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: buildFakeAgent(t, "fakeagent")}})
	for name, c := range map[string]struct {
		spec Spec
		want string
	}{
		"no harness":        {Spec{Prompt: "hi"}, `"" names no harness`},
		"an unknown one":    {Spec{Harness: "gone", Prompt: "hi"}, `"gone" names no harness`},
		"one of the server": {Spec{Harness: harness.Topos, Prompt: "hi"}, `"topos" names no harness with a program`},
		"no question":       {Spec{Harness: harness.Claude}, "asked nothing"},
	} {
		if _, err := b.Launch(t.Context(), c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestHostBackend_Kill_Escalates(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	spec := Spec{
		Name:    "wallfacer-test-kill",
		Harness: harness.Claude,
		Env:     map[string]string{"FAKEAGENT_SLEEP": "10"},
		Prompt:  "wait",
		Cwd:     t.TempDir(),
	}
	h, err := b.Launch(context.Background(), spec)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}

	// Drain output in the background so pipes don't block.
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.ReadAll(h.Stdout()) }()
	go func() { defer wg.Done(); _, _ = io.ReadAll(h.Stderr()) }()

	// Give the child a moment to install its sleep.
	time.Sleep(100 * time.Millisecond)

	if err := h.Kill(); err != nil {
		t.Fatalf("kill: %v", err)
	}

	done := make(chan int, 1)
	go func() {
		code, _ := h.Wait()
		done <- code
	}()

	select {
	case <-done:
		// success
	case <-time.After(8 * time.Second):
		t.Fatal("Wait did not return within 8s after Kill")
	}
	wg.Wait()

	// After Wait, the handle should be deregistered from List.
	infos, _ := b.List(context.Background())
	for _, info := range infos {
		if info.Name == spec.Name {
			t.Errorf("handle %q still in List after Wait", spec.Name)
		}
	}
}

func TestHostBackend_List(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})

	// Use a sleeping fakeagent so List catches it mid-flight.
	spec := Spec{
		Name:    "wallfacer-list-a",
		Harness: harness.Claude,
		Env:     map[string]string{"FAKEAGENT_SLEEP": "3"},
		Labels:  map[string]string{"wallfacer.task.id": "task-abc"},
		Prompt:  "x",
		Cwd:     t.TempDir(),
	}
	h, err := b.Launch(context.Background(), spec)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	// Drain in the background so the pipe doesn't backpressure the child.
	go func() { _, _ = io.ReadAll(h.Stdout()) }()
	go func() { _, _ = io.ReadAll(h.Stderr()) }()

	time.Sleep(150 * time.Millisecond)

	infos, err := b.List(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(infos) != 1 {
		t.Fatalf("expected 1 entry, got %d: %+v", len(infos), infos)
	}
	info := infos[0]
	if info.Name != spec.Name {
		t.Errorf("name = %q; want %q", info.Name, spec.Name)
	}
	if info.TaskID != "task-abc" {
		t.Errorf("task id = %q; want task-abc (from labels)", info.TaskID)
	}
	if info.Image != "host" {
		t.Errorf("image = %q; want host", info.Image)
	}
	if !strings.HasPrefix(info.Status, "Host PID") {
		t.Errorf("status = %q; want prefix 'Host PID'", info.Status)
	}

	_ = h.Kill()
	_, _ = h.Wait()
}

// TestBuildChildEnv_ParsesEnvFile verifies that buildChildEnv reads the env
// file via envconfig.ReadRaw. Beyond the basics (blank/# lines, quote
// stripping) the shared parser also honors "export " prefixes and strips
// quote-aware inline "#" comments, which the previous local parseEnvFile did
// not. spec.Env still overlays the file on collision.
func TestBuildChildEnv_ParsesEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "" +
		"# comment\n" +
		"A=1\n" +
		"B=\"quoted value\"\n" +
		"\n" +
		"C='single'\n" +
		"D=no_quotes\n" +
		"export E=exported\n" + // export prefix honored
		"F=val # trailing comment\n" + // inline comment stripped
		"G=\"with # hash\"\n" // hash inside quotes preserved
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	b := &HostBackend{}
	env, err := b.buildChildEnv(Spec{
		EnvFile: path,
		Env:     map[string]string{"A": "overlaid"}, // spec.Env wins on collision
	})

	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			got[k] = v
		}
	}

	want := map[string]string{
		"A": "overlaid",
		"B": "quoted value",
		"C": "single",
		"D": "no_quotes",
		"E": "exported",
		"F": "val",
		"G": "with # hash",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q; want %q", k, got[k], v)
		}
	}
}

func TestSetEnv(t *testing.T) {
	env := []string{"A=1", "B=2", "C=3"}
	env = setEnv(env, "B", "two")
	if env[1] != "B=two" {
		t.Errorf("B override failed: %v", env)
	}
	env = setEnv(env, "D", "4")
	if env[len(env)-1] != "D=4" {
		t.Errorf("D append failed: %v", env)
	}
}
