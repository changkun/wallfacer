// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package atlateretest is a stand-in for the program that connects a computer to latere.ai.
package atlateretest

import (
	"encoding/json/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Device is the ID of the computer that a [Connection] is of.
const Device = "env_1"

// A Folder is one that the person has shared.
type Folder struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

// A Connection answers on the socket of a computer.
type Connection struct {
	State string // the folder for XDG_STATE_HOME

	mu      sync.Mutex
	state   string
	folders []Folder
}

// Connect has a computer be connected, with folders that the agent may change, until the test ends.
func Connect(t testing.TB, folders ...string) *Connection {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the agent of latere.ai uses no computer with Windows")
	}
	// The path of a socket has about a hundred bytes at most, which the usual folder for temporary
	// files can have used up already.
	dir, err := os.MkdirTemp("/tmp", "wf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	c := &Connection{State: dir, state: "online"}
	for _, f := range folders {
		c.folders = append(c.folders, Folder{Path: f, Write: true})
	}
	at := filepath.Join(dir, "latere", "devices", "control.sock")
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	socket, err := new(net.ListenConfig).Listen(t.Context(), "unix", at)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: c}
	var done sync.WaitGroup
	done.Go(func() { _ = server.Serve(socket) })
	t.Cleanup(func() {
		_ = server.Close()
		done.Wait()
	})
	return c
}

// Is has the computer be in another state, such as "paused".
func (c *Connection) Is(state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = state
}

// Share has the person share these folders in the place of the ones before.
func (c *Connection) Share(folders ...Folder) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.folders = folders
}

func (c *Connection) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var answer any
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/status":
		answer = map[string]any{"device": Device, "name": "laptop", "state": c.state}
	case "GET /v1/policy":
		answer = map[string]any{"device": Device, "name": "laptop", "session_start": "allow", "folders": c.folders}
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.MarshalWrite(w, answer, jsonopt.Write)
}
