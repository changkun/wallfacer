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
	silent  bool // see [Connection.KeepFolders]
}

// NotConnected is what a person is told of a computer that is not connected. One with Windows cannot
// be, so a test that goes on with [Connect] ends there.
func NotConnected() string {
	if runtime.GOOS == "windows" {
		return "The agent of latere.ai cannot use a computer with Windows."
	}
	return "This computer is not connected to latere.ai."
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
	succeed(t, err)
	t.Cleanup(func() { succeed(t, os.RemoveAll(dir)) })
	c := &Connection{State: dir, state: "online"}
	for _, f := range folders {
		c.folders = append(c.folders, Folder{Path: f, Write: true})
	}
	at := filepath.Join(dir, "latere", "devices", "control.sock")
	succeed(t, os.MkdirAll(filepath.Dir(at), 0o700))
	socket, err := new(net.ListenConfig).Listen(t.Context(), "unix", at)
	succeed(t, err)
	server := &http.Server{Handler: c}
	var done sync.WaitGroup
	done.Go(func() { _ = server.Serve(socket) })
	t.Cleanup(func() {
		_ = server.Close()
		done.Wait()
	})
	return c
}

func succeed(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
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

// KeepFolders has the program say no more which folders are shared.
func (c *Connection) KeepFolders() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.silent = true
}

func (c *Connection) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	answer := map[string]any{"device": Device, "name": "laptop"}
	switch asked := r.Method + " " + r.URL.Path; {
	case asked == "GET /v1/status":
		answer["state"] = c.state
	case asked == "GET /v1/policy" && !c.silent:
		answer["session_start"], answer["folders"] = "allow", c.folders
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.MarshalWrite(w, answer, jsonopt.Write)
}
