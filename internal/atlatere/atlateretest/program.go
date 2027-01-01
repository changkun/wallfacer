// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atlateretest

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A Program is a stand-in for the latere command in PATH. It is the program of the tests, whose
// TestMain calls [RunAsProgram] first. What it is connected to is in files, so that it outlives
// each run.
type Program struct {
	t      testing.TB
	state  string
	policy string
}

// Install puts the command into PATH, and has the variables of this process name the folders of a
// computer that has never been connected.
func Install(t testing.TB, setenv func(name, value string)) *Program {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the agent of latere.ai uses no computer with Windows")
	}
	dir, err := os.MkdirTemp("/tmp", "wf") // see [Connect]
	succeed(t, err)
	t.Cleanup(func() { succeed(t, os.RemoveAll(dir)) })
	self, err := os.Executable()
	succeed(t, err)
	succeed(t, os.Mkdir(filepath.Join(dir, "bin"), 0o700))
	succeed(t, os.Symlink(self, filepath.Join(dir, "bin", "latere")))
	setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	setenv("XDG_STATE_HOME", dir)
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(dir, "config")
		setenv("XDG_CONFIG_HOME", config)
	}
	return &Program{t: t, state: dir, policy: filepath.Join(config, "latere", "device.yaml")}
}

// State is the folder that XDG_STATE_HOME names.
func (p *Program) State() string { return p.state }

// faults are files below the state, each for something that goes wrong.
const (
	failsFile = "fails" // has what the command says when it ends at once
	fullFile  = "full"
)

// Fails has the command end at once, and say something, or work again when that is empty.
func (p *Program) Fails(says string) { p.fault(failsFile, says) }

// Full has the account have as many computers as it may, or not any more.
func (p *Program) Full(is bool) { p.fault(fullFile, map[bool]string{true: "yes"}[is]) }

func (p *Program) fault(name, text string) {
	p.t.Helper()
	at := filepath.Join(p.state, name)
	if text == "" {
		succeed(p.t, os.Remove(at))
		return
	}
	succeed(p.t, os.WriteFile(at, []byte(text), 0o600))
}

// Runs reports whether the command has its socket open.
func (p *Program) Runs() bool {
	_, err := os.Stat(filepath.Join(p.state, "latere", "devices", "control.sock"))
	return err == nil
}

// Shared returns the folders that the person has shared, and none when the computer was never
// connected.
func (p *Program) Shared() []Folder {
	p.t.Helper()
	kept, err := read(p.policy)
	succeed(p.t, err)
	return kept.Folders
}

// Forget has the computer be removed at latere.ai while the command does not run.
func (p *Program) Forget() {
	p.t.Helper()
	succeed(p.t, os.Remove(p.policy))
}

func read(file string) (policy, error) {
	var kept policy
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return kept, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &kept, jsonopt.Read)
	}
	return kept, err
}

func (c *Connection) full() bool {
	_, err := os.Stat(filepath.Join(c.State, fullFile))
	return err == nil
}

// RunAsProgram is the command, when this process was started as such. It does not return then.
func RunAsProgram() {
	if filepath.Base(os.Args[0]) != "latere" {
		return
	}
	if err := serve(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func serve() error {
	if !slices.Equal(os.Args[1:], []string{"devices", "serve"}) {
		return fmt.Errorf("the stand-in knows no %q", os.Args[1:])
	}
	state := os.Getenv("XDG_STATE_HOME")
	if says, err := os.ReadFile(filepath.Join(state, failsFile)); err == nil {
		return errors.New(string(says))
	}
	for _, name := range []string{"WALLFACER_MODEL", "OPENAI_API_KEY"} {
		if os.Getenv(name) != "" {
			return fmt.Errorf("%s is not for this command", name)
		}
	}
	file := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "latere", "device.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	kept, err := read(file)
	if err != nil {
		return err
	}
	c := &Connection{State: state, state: "online", policy: kept, file: file}
	if kept.Device == "" {
		c.state = "not_connected"
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	socket, err := listen(state)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: c}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	if err := server.Serve(socket); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
