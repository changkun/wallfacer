// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// runFakeCmd handles the re-exec mode where the test binary acts as a fake
// agent command. Called from TestMain when WALLFACER_FAKE_MODE is set.
//
// Supported modes:
//   - "simple": write WALLFACER_FAKE_DIR/output.txt to stdout, exit with WALLFACER_FAKE_EXIT
//   - "stateful": counter-based; output out<N>.txt (or last.txt), increment counter. An
//     agent whose activity is not in of.txt outputs last.txt
//   - "stderr": like simple but also writes stderr.txt to stderr
func runFakeCmd(mode string) {
	dir := os.Getenv("WALLFACER_FAKE_DIR")
	exitCode, _ := strconv.Atoi(os.Getenv("WALLFACER_FAKE_EXIT"))

	switch mode {
	case "simple":
		data, _ := os.ReadFile(filepath.Join(dir, "output.txt"))
		_, _ = os.Stdout.Write(data)
		os.Exit(exitCode)

	case "stateful":
		// Launches can overlap, and one that takes an output takes it from the
		// others.
		outFile := filepath.Join(dir, "last.txt")
		of := readFakeFile(filepath.Join(dir, "of.txt"))
		takes := slices.Contains(strings.Fields(string(of)), os.Getenv("WALLFACER_FAKE_ACTIVITY"))
		for i := 0; takes; i++ {
			next, taken := filepath.Join(dir, fmt.Sprintf("out%d.txt", i)), filepath.Join(dir, fmt.Sprintf("taken%d.txt", i))
			if _, err := os.Stat(taken); err == nil {
				continue
			}
			if err := os.Rename(next, taken); err == nil {
				outFile = taken
				break
			}
			if _, err := os.Stat(taken); err != nil {
				break // no output is left
			}
		}
		_, _ = os.Stdout.Write(readFakeFile(outFile))
		os.Exit(exitCode)

	case "stderr":
		stdout, _ := os.ReadFile(filepath.Join(dir, "stdout.txt"))
		stderr, _ := os.ReadFile(filepath.Join(dir, "stderr.txt"))
		_, _ = os.Stdout.Write(stdout)
		_, _ = os.Stderr.Write(stderr)
		os.Exit(exitCode)

	case "blocking":
		// Block until killed (context cancellation). Use a long sleep
		// so the process stays alive for the test to verify registration.
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	}
}

// readFakeFile returns a file of the fake agent, which fails without it.
func readFakeFile(name string) []byte {
	data, err := os.ReadFile(name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "the fake agent:", err)
		os.Exit(1)
	}
	return data
}

// agentCmd is the command a test runs in place of every agent. env goes to its
// processes alone, so tests with different agents can run side by side.
type agentCmd struct {
	path string
	env  map[string]string
}

// program is a command found on PATH.
func program(name string) agentCmd {
	if p, err := exec.LookPath(name); err == nil {
		name = p
	}
	return agentCmd{path: name}
}

// fakeCmd is the test binary, started again as a fake agent that works in mode
// with the files in dir.
func fakeCmd(t *testing.T, mode, dir string, exitCode int) agentCmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return agentCmd{path: self, env: map[string]string{
		"WALLFACER_FAKE_MODE": mode, "WALLFACER_FAKE_DIR": dir, "WALLFACER_FAKE_EXIT": strconv.Itoa(exitCode),
	}}
}

// backend returns a backend that runs the command for claude and codex.
func (c agentCmd) backend(t testing.TB) executor.Backend {
	t.Helper()
	// Without a lower priority, the deadlines of the tests hold on a busy machine.
	host := executor.NewHostBackend(executor.HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: c.path, harness.Codex: c.path}})
	return cmdBackend{Backend: host, env: c.env}
}

// cmdBackend adds env to what every launch passes to its process.
type cmdBackend struct {
	executor.Backend
	env map[string]string
}

func (b cmdBackend) Launch(ctx context.Context, spec executor.Spec) (executor.Handle, error) {
	env := map[string]string{}
	maps.Copy(env, spec.Env)
	maps.Copy(env, b.env)
	env["WALLFACER_FAKE_ACTIVITY"] = spec.Labels["wallfacer.task.activity"]
	spec.Env = env
	return b.Backend.Launch(ctx, spec)
}

// writeFakeFile gives the fake agent one of its files.
func writeFakeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeCmdScript is an agent that writes output to stdout and exits with
// exitCode.
func fakeCmdScript(t *testing.T, output string, exitCode int) agentCmd {
	t.Helper()
	dir := t.TempDir()
	writeFakeFile(t, dir, "output.txt", output)
	return fakeCmd(t, "simple", dir, exitCode)
}

// fakeStatefulCmd is an agent that writes the next of the outputs at each
// launch, and the last one from then on. They are for the agents that do a task
// and test it, unless other activities are named. An agent for anything else, as
// the summary that is written at the same time, writes the last one and takes none.
func fakeStatefulCmd(t *testing.T, outputs []string, of ...store.SandboxActivity) agentCmd {
	t.Helper()
	dir := t.TempDir()
	if len(of) == 0 {
		of = []store.SandboxActivity{store.SandboxActivityImplementation, store.SandboxActivityTesting}
	}
	writeFakeFile(t, dir, "of.txt", strings.Trim(fmt.Sprint(of), "[]"))
	for i, o := range outputs {
		writeFakeFile(t, dir, fmt.Sprintf("out%d.txt", i), o)
	}
	writeFakeFile(t, dir, "last.txt", outputs[len(outputs)-1])
	return fakeCmd(t, "stateful", dir, 0)
}

// fakeCmdScriptWithStderr is an agent that writes to both streams and exits
// with exitCode.
func fakeCmdScriptWithStderr(t *testing.T, stdout, stderr string, exitCode int) agentCmd {
	t.Helper()
	dir := t.TempDir()
	writeFakeFile(t, dir, "stdout.txt", stdout)
	writeFakeFile(t, dir, "stderr.txt", stderr)
	return fakeCmd(t, "stderr", dir, exitCode)
}

// fakeBlockingCmd is an agent that runs until it is killed.
func fakeBlockingCmd(t *testing.T) agentCmd {
	t.Helper()
	return fakeCmd(t, "blocking", t.TempDir(), 0)
}
