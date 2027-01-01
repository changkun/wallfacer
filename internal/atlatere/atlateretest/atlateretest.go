// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package atlateretest is a stand-in for the program that connects a computer to latere.ai.
package atlateretest

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

	mu     sync.Mutex
	state  string
	policy policy
	silent bool // see [Connection.KeepFolders]
	asked  int
	file   string // where the policy is kept, for a [Program]
}

// policy is what the person has allowed.
type policy struct {
	Device       string   `json:"device,omitempty"`
	SessionStart string   `json:"session_start"`
	Folders      []Folder `json:"folders"`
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
	c := &Connection{State: dir, state: "online", policy: policy{Device: Device, SessionStart: "allow"}}
	for _, f := range folders {
		c.policy.Folders = append(c.policy.Folders, Folder{Path: f, Write: true})
	}
	socket, err := listen(dir)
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

// listen opens the socket of a computer.
func listen(state string) (net.Listener, error) {
	at := filepath.Join(state, "latere", "devices", "control.sock")
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return nil, err
	}
	return new(net.ListenConfig).Listen(context.Background(), "unix", at)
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
	c.policy.Folders = folders
}

// AsksFirst has the person be asked before each session.
func (c *Connection) AsksFirst() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.policy.SessionStart = "ask"
}

// Asked returns how often somebody has asked it for something.
func (c *Connection) Asked() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked
}

// Shared returns the folders that the person has shared.
func (c *Connection) Shared() []Folder {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.policy.Folders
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
	c.asked++
	answer, refused := c.answer(r)
	if refused != "" {
		w.WriteHeader(http.StatusConflict)
		answer = map[string]any{"error": map[string]any{"code": refused, "message": "The stand-in refuses", "details": map[string]any{}}}
	}
	if answer == nil {
		http.NotFound(w, r)
		return
	}
	_ = json.MarshalWrite(w, answer, jsonopt.Write)
}

// answer returns what a request gets, which is nothing for one that the program does not know, or
// the code of a refusal.
func (c *Connection) answer(r *http.Request) (answer map[string]any, refused string) {
	connected := c.state != "not_connected"
	switch asked := r.Method + " " + r.URL.Path; {
	case asked == "GET /v1/status":
		return map[string]any{"device": c.policy.Device, "name": "laptop", "state": c.state}, ""
	case asked == "GET /v1/policy" && !c.silent && connected:
		return map[string]any{"device": c.policy.Device, "session_start": c.policy.SessionStart, "folders": c.policy.Folders}, ""
	case asked == "PUT /v1/policy" && connected:
		var change struct {
			Folders []Folder `json:"folders"`
		}
		if json.UnmarshalRead(r.Body, &change, jsonopt.Read) != nil {
			return nil, "device_policy_invalid"
		}
		c.policy.Folders = change.Folders
		return c.keep()
	case asked == "GET /v1/connect" && !connected:
		folder := r.URL.Query().Get("folder")
		terms := policy{SessionStart: r.URL.Query().Get("session_start"), Folders: []Folder{{Path: folder, Write: true}}}
		problems := []string{}
		if strings.HasPrefix(folder, "//") {
			problems = append(problems, "the folder is none")
		}
		return map[string]any{
			"policy": terms, "consent": consentTo(terms), "problems": problems,
			"facts": factsOf(terms),
		}, ""
	case asked == "POST /v1/connect" && !connected:
		var agreed struct {
			Policy  policy `json:"policy"`
			Consent string `json:"consent"`
		}
		if json.UnmarshalRead(r.Body, &agreed, jsonopt.Read) != nil || agreed.Consent != consentTo(agreed.Policy) {
			return nil, "device_not_confirmed"
		}
		if c.full() {
			return nil, "device_limit"
		}
		c.policy, c.state = agreed.Policy, "online"
		c.policy.Device = Device
		return c.keep()
	}
	return nil, ""
}

// consentTo is a digest of the terms, which are short enough to be their own.
func consentTo(terms policy) string { return fmt.Sprintf("sha256:%+v", terms) }

func (c *Connection) keep() (map[string]any, string) {
	if c.file != "" {
		raw, err := json.Marshal(c.policy, jsonopt.Write)
		if err != nil || os.WriteFile(c.file, raw, 0o600) != nil {
			return nil, "device_policy_invalid"
		}
	}
	return map[string]any{"state": c.state}, ""
}
