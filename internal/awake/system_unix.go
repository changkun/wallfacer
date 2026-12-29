// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package awake

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/product"
)

// System asks the operating system to stay awake.
func System() (Hold, error) { return run(program(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"))) }

// why is what the system shows to a person who asks what keeps the computer awake.
const why = "Agents are at work"

// waits says that it has begun, which is once the system stays awake, and ends with its
// input. So the hold ends with this process, however that ends.
var waits = []string{"sh", "-c", "echo && exec cat"}

// program returns the program that keeps a system awake for as long as waits runs.
func program(system, desktop string) []string {
	switch {
	case system == "darwin":
		return append([]string{"caffeinate", "-i"}, waits...)
	case strings.Contains(desktop, "GNOME"):
		// GNOME decides by itself when it is time to sleep, and hears only this one.
		return append([]string{"gnome-session-inhibit", "--app-id", "wallfacer", "--reason", why, "--inhibit", "suspend"}, waits...)
	default:
		return append([]string{"systemd-inhibit", "--what=idle:sleep", "--who=" + product.Name, "--why=" + why}, waits...)
	}
}

// process is a program that keeps the computer awake while it runs.
type process struct {
	input io.Closer
	ended chan struct{}
	once  sync.Once
}

func run(args []string) (Hold, error) {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotHere, err)
	}
	cmd := exec.Command(path, args[1:]...) //nolint:noctx // it runs until it is released
	var said bytes.Buffer
	cmd.Stderr = &said
	input, inErr := cmd.StdinPipe()
	output, outErr := cmd.StdoutPipe()
	if err := errors.Join(inErr, outErr); err != nil {
		return nil, fmt.Errorf("keep the computer awake: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("keep the computer awake: %w", err)
	}
	if _, err := io.ReadFull(output, make([]byte, 1)); err != nil {
		return nil, fmt.Errorf("keep the computer awake: %w: %s", errors.Join(err, cmd.Wait()), bytes.TrimSpace(said.Bytes()))
	}
	p := &process{input: input, ended: make(chan struct{})}
	go func() {
		defer close(p.ended)
		_ = cmd.Wait() // how it ended changes nothing: the computer is not kept awake any more
	}()
	return p, nil
}

func (p *process) Ended() <-chan struct{} { return p.ended }

func (p *process) Release() {
	p.once.Do(func() { _ = p.input.Close() }) // a pipe whose program has ended already
	<-p.ended
}
