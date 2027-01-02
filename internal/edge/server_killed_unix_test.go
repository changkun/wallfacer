// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package edge

import (
	"bytes"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// The person tests a key before it is saved, and the server is killed meanwhile. The key is then
// nowhere on the disk, nothing is in the temporary folder of the system, and the next server
// removes what is left in its own.
func TestServerProcess_KilledWhileItTestsAKey(t *testing.T) {
	for _, tc := range []struct{ account, field, variable, program string }{
		{"claude", "api_key", "ANTHROPIC_API_KEY", "WALLFACER_HOST_CLAUDE_BINARY"},
		{"grok", "xai_api_key", "XAI_API_KEY", "WALLFACER_HOST_GROK_BINARY"},          // reads its prompt from a file
		{"openai", "openai_api_key", "OPENAI_API_KEY", "WALLFACER_HOST_CODEX_BINARY"}, // writes its answer into one
	} {
		t.Run(tc.account, func(t *testing.T) {
			t.Parallel()
			const key = "sk-entered-and-never-saved"
			s := newWorkspaceServer(t)
			begun, temporary := filepath.Join(t.TempDir(), "begun"), t.TempDir()
			agent := filepath.Join(t.TempDir(), "agent")
			script := "#!/bin/sh\nenv > '" + begun + ".tmp' && mv '" + begun + ".tmp' '" + begun + "'\nexec sleep 600\n"
			if err := os.WriteFile(agent, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			settings := "WALLFACER_SERVER_API_KEY=key-1\nWALLFACER_AGENT_NICE=-1\n" + tc.program + "=" + agent + "\n"
			if err := os.WriteFile(filepath.Join(s.configDir, ".env"), []byte(settings), 0o600); err != nil {
				t.Fatal(err)
			}
			server := []string{"env", "TMPDIR=" + temporary, os.Args[0]}
			p := s.startProcess(server...)
			answered := p.post("/api/env/test", `{"account":"`+tc.account+`","`+tc.field+`":"`+key+`"}`)
			testwait.Until(t, func() bool { _, err := os.Stat(begun); return err == nil }, "the agent to begin")
			p.signal(syscall.SIGKILL)
			p.end()
			if err := <-answered; err == nil {
				t.Fatal("the test was over before the server was killed, and this one shows nothing")
			}
			if environment, err := os.ReadFile(begun); err != nil || !strings.Contains(string(environment), "\n"+tc.variable+"="+key+"\n") {
				t.Errorf("the agent works with %s, %v, want the key", environment, err)
			}
			for _, file := range filesWith(t, s.configDir, key) {
				t.Errorf("the key is in %s", file)
			}
			for _, name := range namesIn(t, temporary) {
				t.Errorf("%s is left in the temporary folder of the system", name)
			}

			own := filepath.Join(s.configDir, "tmp")
			left := foldersIn(t, own)
			if len(left) != 1 {
				t.Fatalf("the server that was killed has left %q, want its folder", left)
			}
			next := s.startProcess(server...)
			if now := foldersIn(t, own); len(now) != 1 || now[0] == left[0] {
				t.Errorf("the next server has %q beside its own folder, want nothing of %q", now, left)
			}
			next.signal(syscall.SIGTERM)
			next.end()
			if now := foldersIn(t, own); len(now) != 0 {
				t.Errorf("a server that has ended has left %q", now)
			}
		})
	}
}

// post sends a request that the server may never answer. What comes from the channel is the error.
func (p *serverProcess) post(path, body string) <-chan error {
	p.Helper()
	req, err := http.NewRequestWithContext(p.Context(), http.MethodPost, p.url+path, strings.NewReader(body))
	if err != nil {
		p.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer key-1")
	answered := make(chan error, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
		answered <- err
	}()
	return answered
}

// filesWith returns the files below dir that contain a text.
func filesWith(t *testing.T, dir, text string) (with []string) {
	t.Helper()
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if bytes.Contains(content, []byte(text)) {
			with = append(with, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return with
}

func namesIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func foldersIn(t *testing.T, dir string) (names []string) {
	t.Helper()
	for _, name := range namesIn(t, dir) {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.IsDir() {
			names = append(names, name)
		}
	}
	return names
}
