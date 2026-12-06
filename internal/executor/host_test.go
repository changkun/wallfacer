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
	"syscall"
	"testing"
	"time"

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

func TestNewHostBackend_UnresolvedClaudeDefersToLaunch(t *testing.T) {
	// Construction is best-effort: an unresolvable claude must NOT block
	// NewHostBackend. (Regression: it used to error here, and
	// runner.NewRunner turned that into logger.Fatal/os.Exit, killing the
	// whole test binary on hosts without the claude CLI — exactly what CI
	// hit.) The error surfaces at Launch instead.
	b, err := NewHostBackend(HostBackendConfig{
		ClaudeBinary: "/no/such/binary",
	})
	if err != nil {
		t.Fatalf("construction should be best-effort; got: %v", err)
	}
	if b == nil {
		t.Fatal("expected non-nil backend")
	}

	_, lerr := b.Launch(context.Background(), ContainerSpec{
		Name:    "wallfacer-test-unresolved-claude",
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
		WorkDir: t.TempDir(),
	})
	if lerr == nil {
		t.Fatal("expected launch error for unresolved claude")
	}
	if !strings.Contains(lerr.Error(), "claude") {
		t.Errorf("launch error should mention claude; got: %v", lerr)
	}
}

func TestRequireClaude(t *testing.T) {
	// RequireClaude is the explicit gate `wallfacer run` uses to fail fast.
	if err := RequireClaude("/no/such/binary"); err == nil {
		t.Error("expected error for missing claude binary")
	}
	bin := buildFakeAgent(t, "fakeagent")
	if err := RequireClaude(bin); err != nil {
		t.Errorf("expected nil error for resolvable claude; got: %v", err)
	}
}

func TestNewHostBackend_MissingCodexIsTolerated(t *testing.T) {
	// Codex is best-effort for now (Launch rejects it anyway). Missing
	// codex must not block construction.
	bin := buildFakeAgent(t, "fakeagent")
	_, err := NewHostBackend(HostBackendConfig{
		ClaudeBinary: bin,
		CodexBinary:  "/no/such/binary",
	})
	if err != nil {
		t.Errorf("construction should succeed without codex; got: %v", err)
	}
}

// Codex-mode tests live in host_codex_test.go.

// launchAndDrain runs Launch with a minimal spec and returns the parsed NDJSON
// init record the fakeagent emits. Useful for asserting argv / env wiring.
func launchAndDrain(t *testing.T, b *HostBackend, spec ContainerSpec) map[string]any {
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
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	spec := ContainerSpec{
		Name:    "wallfacer-test-argv",
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
		Cmd:     []string{"-p", "hello world", "--model", "sonnet-4-6"},
		WorkDir: t.TempDir(),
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
// at the executor altitude: a plain claude launch (no instructions path) must
// pass no --append-system-prompt at all, so the retired /fast hint cannot leak
// back through requestFromClaudeSpec / BuildArgv.
func TestHostBackend_Launch_NoFastPrompt(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	spec := ContainerSpec{
		Name:    "wallfacer-test-nofast",
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
		Cmd:     []string{"-p", "hi"},
		WorkDir: t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)
	if got["append"] != "" {
		t.Errorf("plain launch must not append a system prompt; got append=%q", got["append"])
	}
}

func TestHostBackend_Launch_ResumeFlag(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	spec := ContainerSpec{
		Name:    "wallfacer-test-resume",
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
		Cmd:     []string{"-p", "continue", "--resume", "sess-42"},
		WorkDir: t.TempDir(),
	}
	got := launchAndDrain(t, b, spec)
	if got["resume"] != "sess-42" {
		t.Errorf("resume = %q; want sess-42", got["resume"])
	}
}

func TestHostBackend_Launch_EnvMerge(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	envFile := filepath.Join(t.TempDir(), ".env")
	// A=1 from file; B=2 from file but overridden by spec.Env to 3; C=4 only in spec.Env.
	if err := os.WriteFile(envFile, []byte("FAKEAGENT_A=1\nFAKEAGENT_B=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := ContainerSpec{
		Name:    "wallfacer-test-envmerge",
		EnvFile: envFile,
		Env: map[string]string{
			"WALLFACER_AGENT": "claude",
			"FAKEAGENT_B":     "3",
			"FAKEAGENT_C":     "4",
		},
		Cmd:     []string{"-p", "hi"},
		WorkDir: t.TempDir(),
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
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	wd := t.TempDir()
	// t.TempDir returns an evaluated path on darwin/linux, but symlinks under
	// /var → /private/var can still bite. Resolve once for the assertion.
	resolved, err := filepath.EvalSymlinks(wd)
	if err != nil {
		resolved = wd
	}

	spec := ContainerSpec{
		Name:    "wallfacer-test-workdir",
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
		Cmd:     []string{"-p", "hi"},
		WorkDir: wd,
	}
	got := launchAndDrain(t, b, spec)
	cwd, _ := got["cwd"].(string)
	resolvedCwd, _ := filepath.EvalSymlinks(cwd)
	if resolvedCwd != resolved {
		t.Errorf("cwd = %q (resolved %q); want %q", cwd, resolvedCwd, resolved)
	}
}

// TestHostBackend_Launch_NoWorkDirRunsInScratchDir verifies that a launch with
// no working directory runs in a fresh empty directory, not the server's own,
// and that the directory is gone once the process is reaped.
func TestHostBackend_Launch_NoWorkDirRunsInScratchDir(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	spec := ContainerSpec{
		Name: "wallfacer-test-scratch",
		Env:  map[string]string{"WALLFACER_AGENT": "claude"},
		Cmd:  []string{"-p", "hi"},
	}
	got := launchAndDrain(t, b, spec)
	cwd, _ := got["cwd"].(string)
	resolvedCwd, _ := filepath.EvalSymlinks(filepath.Dir(cwd))
	resolvedTmp, _ := filepath.EvalSymlinks(tmp)
	if resolvedCwd != resolvedTmp || !strings.HasPrefix(filepath.Base(cwd), "wallfacer-agent-") {
		t.Errorf("cwd = %q, want a wallfacer-agent-* directory under %q", cwd, tmp)
	}
	if _, err := os.Stat(cwd); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("scratch directory %q still exists after the process was reaped: %v", cwd, err)
	}
}

func TestHostBackend_Launch_MissingAgentEnv(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	_, err := b.Launch(context.Background(), ContainerSpec{
		Name:    "wallfacer-test-noagent",
		Cmd:     []string{"-p", "hi"},
		WorkDir: t.TempDir(),
	})
	if err == nil || !strings.Contains(err.Error(), "WALLFACER_AGENT") {
		t.Errorf("expected WALLFACER_AGENT error; got: %v", err)
	}
}

func TestHostBackend_Kill_Escalates(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	spec := ContainerSpec{
		Name: "wallfacer-test-kill",
		Env: map[string]string{
			"WALLFACER_AGENT": "claude",
			"FAKEAGENT_SLEEP": "10",
		},
		Cmd:     []string{"-p", "wait"},
		WorkDir: t.TempDir(),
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

// TestHostBackend_Kill_EscalatesImmediatelyWhenSignalUnsupported simulates the
// Windows case where the graceful signal cannot be delivered: Kill must escalate
// to a hard kill at once instead of waiting out the 5 s SIGTERM grace period.
// Without the immediate escalation the child survives until the 5 s fallback and
// this test (which only waits 3 s) fails — mirroring TestRunContainerRegistersHandleForKill
// on Windows CI.
func TestHostBackend_Kill_EscalatesImmediatelyWhenSignalUnsupported(t *testing.T) {
	// Inject a signal the OS rejects so Process.Signal returns an error,
	// reproducing Windows behavior on any platform. Not parallel: gracefulSig
	// is process-global mutable state.
	orig := gracefulSig
	gracefulSig = syscall.Signal(0x7f) // out-of-range signal number → EINVAL
	t.Cleanup(func() { gracefulSig = orig })

	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	spec := ContainerSpec{
		Name: "wallfacer-test-kill-unsupported",
		Env: map[string]string{
			"WALLFACER_AGENT": "claude",
			"FAKEAGENT_SLEEP": "60",
		},
		Cmd:     []string{"-p", "wait"},
		WorkDir: t.TempDir(),
	}
	h, err := b.Launch(context.Background(), spec)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.ReadAll(h.Stdout()) }()
	go func() { defer wg.Done(); _, _ = io.ReadAll(h.Stderr()) }()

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
		// success: escalation happened well before the 5 s grace period.
	case <-time.After(3 * time.Second):
		t.Fatal("Kill did not escalate immediately when the graceful signal was unsupported")
	}
	wg.Wait()
}

func TestHostBackend_List(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, _ := NewHostBackend(HostBackendConfig{AgentNice: -1, ClaudeBinary: bin, CodexBinary: bin})

	// Use a sleeping fakeagent so List catches it mid-flight.
	spec := ContainerSpec{
		Name: "wallfacer-list-a",
		Env: map[string]string{
			"WALLFACER_AGENT": "claude",
			"FAKEAGENT_SLEEP": "3",
		},
		Labels:  map[string]string{"wallfacer.task.id": "task-abc"},
		Cmd:     []string{"-p", "x"},
		WorkDir: t.TempDir(),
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
	env, err := b.buildChildEnv(ContainerSpec{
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

// TestBuildChildEnv_LeavesOutServerSettings verifies that an agent inherits
// no WALLFACER_* setting from the server's environment or the env file, the
// server API key among them, while provider credentials and the variables the
// runner passes through spec.Env reach it.
func TestBuildChildEnv_LeavesOutServerSettings(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "from-process")
	t.Setenv("WALLFACER_PLAIN_SETTING", "from-process")
	path := filepath.Join(t.TempDir(), ".env")
	content := "" +
		"WALLFACER_SERVER_API_KEY=from-file\n" +
		"WALLFACER_HOST_CLAUDE_BINARY=/opt/claude\n" +
		"ANTHROPIC_API_KEY=sk-test\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	b := &HostBackend{}
	env, err := b.buildChildEnv(ContainerSpec{
		EnvFile: path,
		Env:     map[string]string{"WALLFACER_AGENT": "claude"},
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

	for _, k := range []string{"WALLFACER_SERVER_API_KEY", "WALLFACER_PLAIN_SETTING", "WALLFACER_HOST_CLAUDE_BINARY"} {
		if v, ok := got[k]; ok {
			t.Errorf("%s = %q reached the agent; want it left out", k, v)
		}
	}
	if got["ANTHROPIC_API_KEY"] != "sk-test" {
		t.Errorf("ANTHROPIC_API_KEY = %q; want the env file's value", got["ANTHROPIC_API_KEY"])
	}
	if got["WALLFACER_AGENT"] != "claude" {
		t.Errorf("WALLFACER_AGENT = %q; want the spec's value", got["WALLFACER_AGENT"])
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
