// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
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
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The variables that turn this test binary into an agent: what it prints, what
// it leaves in codex's last-message file, and whether it then stays running
// until it is stopped.
const (
	stdoutVar = "WALLFACER_OUTSIDE_STDOUT"
	lastVar   = "WALLFACER_OUTSIDE_LAST"
	stayVar   = "WALLFACER_OUTSIDE_STAY"
	errVar    = "WALLFACER_OUTSIDE_STDERR" // bytes to write to stderr before anything else
	childVar  = "WALLFACER_OUTSIDE_CHILD"  // leave a child behind that holds the output open
)

// These, as the text to print, make the agent print its command line, and its
// command line with the length of what is on its input.
const (
	printArgs  = "<args>"
	printInput = "<input>"
)

func init() {
	out, isAgent := os.LookupEnv(stdoutVar)
	if !isAgent {
		return
	}
	if k := slices.Index(os.Args, "--output-last-message"); k > 0 {
		if err := os.WriteFile(os.Args[k+1], []byte(os.Getenv(lastVar)), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if n, _ := strconv.Atoi(os.Getenv(errVar)); n > 0 {
		fmt.Fprint(os.Stderr, strings.Repeat("e", n))
	}
	if os.Getenv(childVar) != "" {
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), childVar+"=", stdoutVar+"=", stayVar+"=1")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(child.Process.Pid)
	}
	if path, isFile := strings.CutPrefix(out, "@"); isFile {
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		out = string(data)
	}
	if out == printArgs || out == printInput {
		line := strings.Join(os.Args[1:], " ")
		if out == printInput {
			n, _ := io.Copy(io.Discard, os.Stdin)
			line += fmt.Sprintf(" <%d", n)
		}
		out = line + "\n"
	}
	fmt.Print(out)
	if os.Getenv(stayVar) != "" {
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

// newBackend returns a backend for one agent at a time that runs this binary.
func newBackend(t *testing.T) *executor.HostBackend {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := executor.NewHostBackend(executor.HostBackendConfig{
		ClaudeBinary: self, CodexBinary: self, OpenCodeBinary: self, AgentNice: -1, MaxAgents: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// agentSpec describes a run of the agent id that prints stdout.
func agentSpec(t *testing.T, id harness.ID, stdout string, env ...string) executor.Spec {
	t.Helper()
	if len(stdout) > 10_000 { // more than a variable may hold
		path := filepath.Join(t.TempDir(), "stdout")
		if err := os.WriteFile(path, []byte(stdout), 0o600); err != nil {
			t.Fatal(err)
		}
		stdout = "@" + path
	}
	spec := executor.Spec{
		Name:    "wallfacer-outside-" + string(id),
		Labels:  map[string]string{"wallfacer.task.id": "task-1"},
		Env:     map[string]string{"WALLFACER_AGENT": string(id), stdoutVar: stdout},
		Cmd:     []string{"-p", "hello"},
		WorkDir: t.TempDir(),
	}
	for i := 0; i < len(env); i += 2 {
		spec.Env[env[i]] = env[i+1]
	}
	return spec
}

// TestEdge_StreamEndsInAResult checks what the caller reads from an agent that
// has no result record of its own: each line as the agent printed it, JSON or
// not, and then one record with the answer, the session and the usage.
func TestEdge_StreamEndsInAResult(t *testing.T) {
	const noise = "warning: update available\n"
	for _, tc := range []struct {
		name   string
		id     harness.ID
		stdout string
		last   string
		want   map[string]any
	}{
		{
			"codex", harness.Codex,
			noise + `{"type":"turn.completed","session_id":"s1","usage":{"input_tokens":5,"cache_read_input_tokens":4,"cached_input_tokens":9}}` + "\n", "  all done \n",
			map[string]any{"session_id": "s1", "result": "all done", "is_error": false},
		},
		{"codex without output", harness.Codex, "", "", map[string]any{"result": "", "is_error": true}},
		{
			"opencode", harness.OpenCode, noise + `{"type":"text","sessionID":"s2","part":{"text":"hi"}}` + "\n", "",
			map[string]any{"sessionID": "s2", "result": "hi", "is_error": false, "stop_reason": "end_turn"},
		},
		{
			"codex with a failed turn", harness.Codex,
			`{"type":"turn.completed"}` + "\n" + `{"type":"turn.failed","error":{"message":"model refused"}}` + "\n", "half an answer",
			map[string]any{"result": "model refused", "is_error": true},
		},
		{
			"codex that stopped after an error", harness.Codex, `{"type":"error","message":"stream lost"}` + "\n", "",
			map[string]any{"result": "stream lost", "is_error": true},
		},
		{
			"codex that got over an error", harness.Codex, `{"type":"error","message":"retrying 1/5"}` + "\n" + `{"type":"turn.completed"}` + "\n", "done",
			map[string]any{"result": "done", "is_error": false},
		},
		{
			"opencode with an error after an answer", harness.OpenCode,
			`{"type":"text","part":{"text":"half"}}` + "\n" + `{"type":"error","error":{"name":"APIError","data":{"message":"overloaded"}}}` + "\n", "",
			map[string]any{"result": "overloaded", "is_error": true},
		},
		{
			"opencode with a very long line", harness.OpenCode, `{"type":"text","part":{"text":"` + strings.Repeat("a", 3<<19) + `"}}` + "\n", "",
			map[string]any{"result": strings.Repeat("a", 3<<19), "is_error": false},
		},
		{
			"opencode with a session error", harness.OpenCode, `{"type":"error","sessionID":"s3"}` + "\n", "",
			map[string]any{"sessionID": "s3", "is_error": true, "stop_reason": "error_during_execution"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := newBackend(t).Launch(context.Background(), agentSpec(t, tc.id, tc.stdout, lastVar, tc.last))
			if err != nil {
				t.Fatal(err)
			}
			out, readErr := io.ReadAll(h.Stdout())
			if code, err := h.Wait(); code != 0 || err != nil || readErr != nil {
				t.Fatalf("exit code %d, %v, read error %v", code, err, readErr)
			}
			rest, copied := bytes.CutPrefix(out, []byte(tc.stdout))
			if !copied {
				t.Fatalf("the stream %q does not start with the agent's own lines", out)
			}
			var final map[string]any
			if err := json.Unmarshal(rest, &final, jsonopt.Read); err != nil {
				t.Fatalf("the rest is not one record: %v\n%s", err, rest)
			}
			for k, want := range tc.want {
				if final[k] != want {
					t.Errorf("%s = %v, want %v", k, final[k], want)
				}
			}
			// Codex reports cached tokens under either name; the first wins.
			if usage, _ := final["usage"].(map[string]any); tc.name == "codex" && usage["cache_read_input_tokens"] != float64(4) {
				t.Errorf("usage = %v, want 4 cached tokens", usage)
			}
		})
	}
}

// TestEdge_AnAgentAlwaysEnds checks what could keep a caller waiting that reads
// one stream after the other: an agent that first writes more to stderr than a
// pipe holds, and one that leaves a child behind with the output still open.
func TestEdge_AnAgentAlwaysEnds(t *testing.T) {
	b := newBackend(t)
	for name, env := range map[string][]string{
		"much on stderr": {errVar, strconv.Itoa(1 << 20)}, "a child left behind": {childVar, "1"},
	} {
		for _, id := range []harness.ID{harness.Claude, harness.Codex} {
			t.Run(name+"/"+string(id), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
				defer cancel()
				h, err := b.Launch(ctx, agentSpec(t, id, "answer\n", env...))
				if err != nil {
					t.Fatal(err)
				}
				out, _ := io.ReadAll(h.Stdout())
				if first, _, _ := strings.Cut(string(out), "\n"); name != "much on stderr" {
					if pid, err := strconv.Atoi(first); err == nil {
						if child, err := os.FindProcess(pid); err == nil {
							_ = child.Kill()
							_, _ = child.Wait()
						}
					}
				}
				errOut, _ := io.ReadAll(h.Stderr())
				code, err := h.Wait()
				if code != 0 || err != nil || ctx.Err() != nil || !strings.Contains(string(out), "answer\n") {
					t.Errorf("exit code %d, %v, %v with output %q", code, err, ctx.Err(), out)
				}
				if name == "much on stderr" && len(errOut) != 1<<20 {
					t.Errorf("%d bytes on stderr, want all", len(errOut))
				}
			})
		}
	}
}

// TestEdge_BudgetOfOne checks a backend that may run one agent: a second
// launch waits until its context ends, the running agent is listed with its
// task, and once it is stopped the next launch goes through.
func TestEdge_BudgetOfOne(t *testing.T) {
	b := newBackend(t)
	ctx := context.Background()
	first, err := b.Launch(ctx, agentSpec(t, harness.Claude, "", stayVar, "1"))
	if err != nil {
		t.Fatal(err)
	}
	infos, err := b.List(ctx)
	if err != nil || len(infos) != 1 || infos[0].TaskID != "task-1" || infos[0].State != "running" || infos[0].Name != first.Name() {
		t.Errorf("List = %+v, %v, want the running agent with its task", infos, err)
	}
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := b.Launch(short, agentSpec(t, harness.Claude, "")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a launch without a free slot = %v, want the context's error", err)
	}
	if err := first.Kill(); err != nil {
		t.Errorf("Kill = %v", err)
	}
	if code, err := first.Wait(); code == 0 {
		t.Errorf("exit code of the stopped agent = 0, %v", err)
	}
	if infos, _ := b.List(ctx); len(infos) != 0 {
		t.Errorf("List after the end = %+v, want none", infos)
	}
	last, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	next, err := b.Launch(last, agentSpec(t, harness.Claude, "answer"))
	if err != nil {
		t.Fatalf("launch after the slot was freed: %v", err)
	}
	if out, err := io.ReadAll(next.Stdout()); err != nil || string(out) != "answer" {
		t.Errorf("output = %q, %v", out, err)
	}
	if code, err := next.Wait(); code != 0 || err != nil {
		t.Errorf("Wait = %d, %v", code, err)
	}
}

// TestEdge_InProcessHarnessIsNoProcess checks that the harness that runs inside
// wallfacer cannot be launched as a process.
func TestEdge_InProcessHarnessIsNoProcess(t *testing.T) {
	if _, err := newBackend(t).Launch(context.Background(), agentSpec(t, harness.Topos, "")); err == nil || !strings.Contains(err.Error(), `unsupported agent "topos"`) {
		t.Errorf("Launch = %v, want it refused", err)
	}
}

// TestEdge_LaunchFailureLeavesNothingBehind launches every agent without a
// binary, and with a binary that was removed after the start. Each launch reports the
// cause, frees its slot of a budget of one, is not listed as running, and
// leaves no temp folder.
func TestEdge_LaunchFailureLeavesNothingBehind(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	gone := filepath.Join(t.TempDir(), "gone.exe")
	if err := os.WriteFile(gone, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	backends := map[string]*executor.HostBackend{}
	for want, cfg := range map[string]executor.HostBackendConfig{
		"binary not resolved": {},
		"start host agent": {
			ClaudeBinary: gone, CodexBinary: gone, CursorBinary: gone, OpenCodeBinary: gone, PiBinary: gone,
		},
	} {
		cfg.AgentNice, cfg.MaxAgents = -1, 1
		b, err := executor.NewHostBackend(cfg)
		if err != nil {
			t.Fatal(err)
		}
		backends[want] = b
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	for want, b := range backends {
		for _, id := range []harness.ID{harness.Claude, harness.Codex, harness.Cursor, harness.OpenCode, harness.Pi} {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			h, err := b.Launch(ctx, agentSpec(t, id, ""))
			cancel()
			if h != nil || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Launch of %s = %v, %v, want an error with %q", id, h, err, want)
			}
		}
		if infos, err := b.List(context.Background()); err != nil || len(infos) != 0 {
			t.Errorf("List = %v, %v, want nothing running", infos, err)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left in the temp folder: %v", left)
	}
}

// TestEdge_AnAgentThatOnlyAnswers checks that such an agent is started without
// its tools, and that its prompt can be longer than an argument.
func TestEdge_AnAgentThatOnlyAnswers(t *testing.T) {
	b := newBackend(t)
	prompt := strings.Repeat("They said something. ", 20_000)
	for id, flag := range map[harness.ID]string{
		harness.Claude: "--tools  --strict-mcp-config", harness.Codex: "--sandbox read-only", harness.OpenCode: "--agent plan",
	} {
		spec := agentSpec(t, id, printInput)
		spec.AnswerOnly = true
		spec.Cmd = []string{"-p", prompt}
		h, err := b.Launch(context.Background(), spec)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		out, _ := io.ReadAll(h.Stdout())
		if code, err := h.Wait(); code != 0 || err != nil {
			t.Fatalf("%s: Wait = %d, %v", id, code, err)
		}
		line, _, _ := strings.Cut(string(out), "\n")
		if want := fmt.Sprintf("<%d", len(prompt)); !strings.Contains(line, flag) || !strings.HasSuffix(line, want) {
			t.Errorf("%s got %q, want %q and %s", id, line, flag, want)
		}
	}
}

// TestEdge_CodexModelFromTheEnvironment checks that a codex launch without a
// model uses CODEX_DEFAULT_MODEL and that a model on the command line wins.
func TestEdge_CodexModelFromTheEnvironment(t *testing.T) {
	b := newBackend(t)
	for want, args := range map[string][]string{"from-env": nil, "from-task": {"--model", "from-task"}} {
		spec := agentSpec(t, harness.Codex, printArgs, "CODEX_DEFAULT_MODEL", "from-env")
		spec.Cmd = append(spec.Cmd, args...)
		h, err := b.Launch(context.Background(), spec)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := io.ReadAll(h.Stdout())
		if code, err := h.Wait(); code != 0 || err != nil {
			t.Fatalf("Wait = %d, %v", code, err)
		}
		if line, _, _ := strings.Cut(string(out), "\n"); !strings.Contains(line, "--model "+want+" ") {
			t.Errorf("with %q codex got %q, want the model %s", args, line, want)
		}
	}
}
