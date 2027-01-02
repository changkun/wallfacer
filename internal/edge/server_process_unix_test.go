// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package edge

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/running"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

// serverProcess is a server in a process of its own, which can die.
type serverProcess struct {
	*testing.T
	cmd       *exec.Cmd
	configDir string
	pipe      io.Closer // that out reads
	out       *bufio.Reader
	url       string
}

// startProcess starts a server in the folder of s, with this command line, and returns when
// it answers.
func (s *workspaceServer) startProcess(line ...string) *serverProcess {
	s.t.Helper()
	p := s.launch(line...)
	p.url = p.waitFor(servesAt)
	return p
}

// launch is startProcess without waiting for the answer.
func (s *workspaceServer) launch(line ...string) *serverProcess {
	s.t.Helper()
	// The server ignores a hangup when the tests do, which run after nohup, but not when they
	// listen for it.
	hangup := make(chan os.Signal, 1)
	signal.Notify(hangup, syscall.SIGHUP)
	defer signal.Stop(hangup)
	p := &serverProcess{T: s.t, configDir: s.configDir, cmd: exec.CommandContext(s.t.Context(), line[0], line[1:]...)}
	p.cmd.Env = append(os.Environ(), processVar+"="+s.configDir)
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		s.t.Fatal(err)
	}
	if err := p.cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	p.pipe, p.out = out, bufio.NewReader(out)
	s.t.Cleanup(func() { // the context of the test has ended, and the server with it
		if s.t.Failed() {
			defer time.AfterFunc(5*time.Second, func() { _ = out.Close() }).Stop()
			said, _ := io.ReadAll(p.out)
			s.t.Logf("what the server has said that nobody read:\n%s", said)
		}
	})
	return p
}

// waitFor returns what stands behind these words, in the first line with them that the
// server prints from now on.
func (p *serverProcess) waitFor(words string) string {
	p.Helper()
	var said strings.Builder
	for {
		line, err := p.out.ReadString('\n')
		if _, value, ok := strings.Cut(line, words); ok {
			return strings.TrimSpace(value)
		}
		said.WriteString(line)
		if err != nil {
			p.Fatalf("the server has ended without %q: %v\n%s", words, err, said.String())
		}
	}
}

func (p *serverProcess) signal(sig os.Signal) {
	p.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		p.Fatal(err)
	}
}

// hold begins a request that the server waits for before it ends, and returns what ends
// the request.
func (p *serverProcess) hold() (release func()) {
	p.Helper()
	conn, err := new(net.Dialer).DialContext(p.Context(), "tcp", strings.TrimPrefix(p.url, "http://"))
	if err != nil {
		p.Fatal(err)
	}
	release = func() { _ = conn.Close() }
	p.Cleanup(release)
	const head = "PUT /api/env HTTP/1.1\r\nHost: localhost\r\nAuthorization: Bearer key-1\r\nExpect: 100-continue\r\nContent-Length: 2\r\n\r\n"
	if _, err := io.WriteString(conn, head); err != nil {
		p.Fatal(err)
	}
	// The server asks for the body when a handler reads it.
	if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || !strings.Contains(line, "100 Continue") {
		p.Fatalf("the server answered %q, %v before it had the whole request", line, err)
	}
	return release
}

// waitForItsEnd returns when the server has begun to end.
func (p *serverProcess) waitForItsEnd() {
	p.Helper()
	testwait.For(p, func() bool {
		conn, err := new(net.Dialer).DialContext(p.Context(), "tcp", strings.TrimPrefix(p.url, "http://"))
		if err == nil {
			_ = conn.Close()
		}
		return err != nil
	})
}

// end waits until the process is gone.
func (p *serverProcess) end() {
	p.Helper()
	_, _ = io.Copy(io.Discard, p.out)
	_ = p.cmd.Wait() // a signal is no way to end without an error
}

// begin starts a task and returns the marks of the processes that its agent then has. The server
// has written down by then that the agent runs, which it does a moment after the start.
func (p *serverProcess) begin(task, pids string) []procgroup.Mark {
	p.Helper()
	req, err := http.NewRequestWithContext(p.Context(), http.MethodPatch, p.url+task, strings.NewReader(`{"status":"in_progress"}`))
	if err != nil {
		p.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer key-1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if body, err := io.ReadAll(res.Body); err != nil || res.StatusCode != http.StatusOK {
		p.Fatalf("start the task: %d %s %v", res.StatusCode, body, err)
	}
	testwait.For(p, func() bool { _, err := os.Stat(pids); return err == nil })
	raw, err := os.ReadFile(pids)
	if err != nil {
		p.Fatal(err)
	}
	var marks []procgroup.Mark
	for field := range strings.FieldsSeq(string(raw)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			p.Fatal(err)
		}
		mark, err := procgroup.MarkOf(pid)
		if err != nil {
			p.Fatal(err)
		}
		p.Cleanup(func() {
			if mark.Runs() {
				_ = syscall.Kill(mark.PID, syscall.SIGKILL)
			}
		})
		marks = append(marks, mark)
	}
	if len(marks) != 2 {
		p.Fatalf("the agent has written %q, want its id and the one of what it has started", raw)
	}
	record := filepath.Join(agentsIn(p.configDir), strconv.Itoa(marks[0].PID)+".json")
	testwait.Until(p, func() bool { _, err := os.Stat(record); return err == nil }, "the server to write down that the agent runs")
	return marks
}

// withAgent prepares the folder of a server with one task, whose agent starts a program,
// writes the ids of both into the file pids, and works until it is stopped.
//
// The task has a title. For one without, the server starts the same program a second time, at
// the same moment, to write one: pids would then have the ids of either, or be empty.
func withAgent(t *testing.T) (s *workspaceServer, task, pids string) {
	t.Helper()
	s = newWorkspaceServer(t)
	_, task = s.add("first", store.TaskStatusBacklog)
	st, err := storetest.NewFileStore(t, filepath.Join(s.configDir, "data", s.list[0].DataKey))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpdateTaskTitle(t.Context(), uuid.MustParse(filepath.Base(task)), "Build it"); err != nil {
		t.Fatal(err)
	}
	if err := workspace.SaveGroups(s.configDir, s.list); err != nil {
		t.Fatal(err)
	}
	pids = filepath.Join(t.TempDir(), "pids")
	agent := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\nsleep 600 &\necho $$ $! > '" + pids + ".tmp' && mv '" + pids + ".tmp' '" + pids + "'\nwait\n"
	if err := os.WriteFile(agent, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := "WALLFACER_SERVER_API_KEY=key-1\nWALLFACER_AGENT_NICE=-1\nWALLFACER_HOST_CLAUDE_BINARY=" + agent + "\n"
	if err := os.WriteFile(filepath.Join(s.configDir, ".env"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return s, task, pids
}

func wantEnded(t *testing.T, marks []procgroup.Mark) {
	t.Helper()
	for i, what := range []string{"the agent", "what the agent has started"} {
		if marks[i].Runs() {
			t.Errorf("%s still runs", what)
		}
	}
}

// Whoever closes the terminal ends the server and its agents. The shell passes the signal on
// and ends, and then the system sends it once more.
func TestServerProcess_EndsWithItsTerminal(t *testing.T) {
	s, task, pids := withAgent(t)
	p := s.startProcess(os.Args[0])
	marks := p.begin(task, pids)
	release := p.hold()
	p.signal(syscall.SIGHUP)
	p.waitForItsEnd()
	p.signal(syscall.SIGHUP)
	release()
	if by := p.waitFor(endedBy); !strings.Contains(by, "hangup") {
		t.Errorf("the server was ended by %q", by)
	}
	p.end()
	wantEnded(t, marks)
}

// What a person reads in the terminal is where the console is, and what has failed.
func TestServerProcess_SaysWhereItRuns(t *testing.T) {
	s, _, _ := withAgent(t)
	p := s.launch(os.Args[0])
	p.url = p.waitFor(servesAt)
	if at := p.waitFor("Wallfacer is running at "); at != p.url {
		t.Errorf("the terminal names %q, the console is at %s", at, p.url)
	}
	for _, key := range []string{"key-1", "another"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, p.url+"/api/config", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	p.signal(syscall.SIGTERM)
	log, err := io.ReadAll(p.out)
	if err != nil {
		t.Fatal(err)
	}
	p.end()
	if lines := strings.Count(string(log), "GET /api/config"); lines != 1 || !strings.Contains(string(log), "status=401") || strings.Contains(string(log), "service=") {
		t.Errorf("want the refused request alone, without the name of the process:\n%s", log)
	}
}

// In "wallfacer run | tee log", a Ctrl-C ends tee as well, and nobody reads what the server
// says from then on.
func TestServerProcess_EndsItsAgentsWithoutAReader(t *testing.T) {
	s, task, pids := withAgent(t)
	p := s.startProcess(os.Args[0])
	marks := p.begin(task, pids)
	if err := p.pipe.Close(); err != nil {
		t.Fatal(err)
	}
	p.signal(os.Interrupt)
	p.end()
	wantEnded(t, marks)
}

// In "wallfacer run | tee log", tee can also end alone. The server and its agents then work on
// without a log, until somebody ends them.
func TestServerProcess_WorksOnWithoutAReader(t *testing.T) {
	s, task, pids := withAgent(t)
	p := s.startProcess(os.Args[0])
	marks := p.begin(task, pids)
	if err := p.pipe.Close(); err != nil {
		t.Fatal(err)
	}
	// A refused request is a line of the log, which is written before the answer is sent.
	for _, want := range []struct {
		key    string
		status int
	}{{"another", http.StatusUnauthorized}, {"key-1", http.StatusOK}} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, p.url+"/api/config", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+want.key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("the server does not answer without a reader: %v", err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want.status {
			t.Errorf("the server answered %d to the key %q, want %d", res.StatusCode, want.key, want.status)
		}
	}
	if !marks[0].Runs() {
		t.Error("the agent has ended with the reader")
	}
	p.signal(os.Interrupt)
	if err := p.cmd.Wait(); err != nil {
		t.Errorf("the server ended with %v, want the good order of a Ctrl-C", err)
	}
	wantEnded(t, marks)
}

// The task of a server that was killed goes on with another agent. The first one must not
// work beside it.
func TestServerProcess_TheNextEndsWhatADeadOneLeft(t *testing.T) {
	s, task, pids := withAgent(t)
	p := s.startProcess(os.Args[0])
	marks := p.begin(task, pids)
	p.signal(syscall.SIGKILL)
	p.end()
	if !marks[0].Runs() {
		t.Fatal("the agent has ended with its server, and this test shows nothing")
	}
	next := s.startProcess(os.Args[0])
	wantEnded(t, marks)
	next.signal(syscall.SIGTERM)
	next.end()
}

// A second server would take the task that the first works on for one of a crash, end its
// agent and put another one to work in its working copy.
func TestServerProcess_ASecondOneLeavesTheTasksAlone(t *testing.T) {
	s, task, pids := withAgent(t)
	p := s.startProcess(os.Args[0])
	marks := p.begin(task, pids)
	second, err := s.tryStart()
	if err == nil {
		second.Shutdown()
	}
	if there, ok := errors.AsType[*running.Elsewhere](err); !ok || there.URL != p.url {
		t.Errorf("the second start ended with %v, want the address %s of the first", err, p.url)
	}
	if !marks[0].Runs() {
		t.Error("the second server has ended the agent of the first")
	}
	file := filepath.Join(s.configDir, "data", "tasks-first", filepath.Base(task), "task.json")
	if raw, err := os.ReadFile(file); err != nil || !regexp.MustCompile(`"status":\s*"in_progress"`).Match(raw) {
		t.Errorf("after the second start the task is %s, %v", raw, err)
	}
	p.signal(syscall.SIGTERM)
	p.end()
}

// Whoever stops a server and starts one at once gets the new one, and is not led to the one
// that ends.
func TestServerProcess_TheNextWaitsForOneThatEnds(t *testing.T) {
	s, _, _ := withAgent(t)
	p := s.startProcess(os.Args[0])
	release := p.hold()
	p.signal(syscall.SIGTERM)
	p.waitForItsEnd()
	next := s.launch(os.Args[0])
	next.waitFor("waiting for another Wallfacer")
	release()
	next.waitFor(servesAt)
	p.end()
	next.signal(syscall.SIGTERM)
	next.end()
}

// A server that was started with nohup outlives its terminal.
func TestServerProcess_OutlivesItsTerminalOnRequest(t *testing.T) {
	s, _, _ := withAgent(t)
	p := s.startProcess("sh", "-c", `trap "" HUP; exec "$0"`, os.Args[0])
	p.signal(syscall.SIGHUP)
	p.signal(syscall.SIGTERM)
	if by := p.waitFor(endedBy); !strings.Contains(by, "terminated") {
		t.Errorf("the server was ended by %q, want only SIGTERM", by)
	}
	p.end()
}
