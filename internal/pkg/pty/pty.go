// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package pty runs a program in a terminal of its own: a pseudo-terminal on macOS and
// Linux, a pseudo console on Windows. It uses the calls of the system and no C.
package pty

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
)

// grace is how long a program may take to end after its terminal is gone.
const grace = 2 * time.Second

// A Size is that of the window of a terminal in characters.
type Size struct{ Cols, Rows uint16 }

// A Terminal is a program and the terminal it runs in. What the program prints has to be
// read, or it stands still.
//
// Read returns io.EOF when everything that was printed is read and no program writes to
// the terminal any more. Write types.
type Terminal struct {
	system

	done    chan struct{}
	code    int
	closing sync.Once
}

// Start starts program in dir, with a terminal of the size.
func Start(dir string, size Size, program string, args ...string) (*Terminal, error) {
	t := &Terminal{done: make(chan struct{})}
	path, err := exec.LookPath(program)
	if err == nil {
		err = t.start(dir, size, path, args)
	}
	if err != nil {
		return nil, fmt.Errorf("pty: start %s: %w", program, err)
	}
	go t.follow()
	return t, nil
}

// Done is closed when the program has ended.
func (t *Terminal) Done() <-chan struct{} { return t.done }

// ExitCode returns what the program ended with. It is -1 while the program runs, and
// for one that was stopped by a signal.
func (t *Terminal) ExitCode() int {
	select {
	case <-t.done:
		return t.code
	default:
		return -1
	}
}

// Close takes the terminal away and ends the programs in it. One that opened a window of
// its own, such as an editor, goes on, as it does when a person closes a terminal.
func (t *Terminal) Close() {
	t.closing.Do(func() {
		t.hangUp()
		select {
		case <-t.done:
		case <-time.After(grace):
			t.kill()
		}
		t.release()
	})
}

// Shell returns the shell that a person expects in a new terminal: the one that SHELL
// names, else that of the system.
func Shell() string {
	usual := shells()
	for _, name := range append([]string{os.Getenv("SHELL")}, usual...) {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return usual[len(usual)-1]
}
