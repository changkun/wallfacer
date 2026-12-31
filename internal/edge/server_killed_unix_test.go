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

// A person enters a key and tests it before it is saved. It is nowhere on the disk when the server
// is killed meanwhile, because nobody would look for it there.
func TestServerProcess_KilledWhileItTestsAKey(t *testing.T) {
	const key = "sk-entered-and-never-saved"
	s := newWorkspaceServer(t)
	begun, temporary := filepath.Join(t.TempDir(), "begun"), t.TempDir()
	agent := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(agent, []byte("#!/bin/sh\nenv > '"+begun+".tmp' && mv '"+begun+".tmp' '"+begun+"'\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	settings := "WALLFACER_SERVER_API_KEY=key-1\nWALLFACER_HOST_CLAUDE_BINARY=" + agent + "\n"
	if err := os.WriteFile(filepath.Join(s.configDir, ".env"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	server := []string{"env", "TMPDIR=" + temporary, os.Args[0]}
	p := s.startProcess(server...)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, p.url+"/api/env/test", strings.NewReader(`{"account":"claude","api_key":"`+key+`"}`))
	if err != nil {
		t.Fatal(err)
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
	testwait.For(t, func() bool { _, err := os.Stat(begun); return err == nil })
	p.signal(syscall.SIGKILL)
	p.end()
	if environment, err := os.ReadFile(begun); err != nil || !strings.Contains(string(environment), "\nANTHROPIC_API_KEY="+key+"\n") {
		t.Errorf("the agent works with %s, %v, want the key", environment, err)
	}
	if err := <-answered; err == nil {
		t.Fatal("the test of the account was over before the server was killed, and this test shows nothing")
	}
	for _, dir := range []string{temporary, s.configDir} {
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			content, err := os.ReadFile(path)
			if bytes.Contains(content, []byte(key)) {
				t.Errorf("the key is in %s", path)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	next := s.startProcess(server...) // ends the agent
	next.signal(syscall.SIGTERM)
	next.end()
}
