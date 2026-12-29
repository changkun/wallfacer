// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"fmt"
	"os"
	"os/exec"
)

// Binaries are the places that the settings name for the programs of harnesses. One that
// is not among them is looked for in PATH.
type Binaries map[ID]string

// Find returns the path of the program of a harness. It looks each time, so that a
// program that is installed while the server runs is there without a restart. When it is
// not on this computer, the error is a [*NotInstalledError].
func (b Binaries) Find(id ID) (string, error) {
	h, ok := Lookup(id)
	if !ok || InProcess(id) {
		return "", fmt.Errorf("%q names no harness with a program", id)
	}
	program := h.Program()
	missing := &NotInstalledError{Program: program, At: b[id]}
	if missing.At != "" {
		if _, err := os.Stat(missing.At); err != nil {
			return "", missing
		}
		return missing.At, nil
	}
	path, err := exec.LookPath(program.Command)
	if err != nil {
		return "", missing
	}
	return path, nil
}

// NotInstalledError is that the program of a harness is not on this computer.
type NotInstalledError struct {
	Program Program
	At      string // where it should be; empty when it was looked for in PATH
}

func (e *NotInstalledError) Error() string {
	if e.At != "" {
		return fmt.Sprintf("there is no program at %s, which %s names", e.At, e.Program.Setting)
	}
	return e.Program.Command + " was not found in PATH"
}

// Advice is what a person can do about it.
func (e *NotInstalledError) Advice() string {
	if e.At != "" {
		return fmt.Sprintf("%s is not at %s, which %s names.", e.Program.Name, e.At, e.Program.Setting)
	}
	return e.Program.Name + " is not on this computer. Settings › Models says how to install it."
}
