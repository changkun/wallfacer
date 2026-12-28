// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package newer

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// updateCommand returns the line for a shell that puts the newest release in the place of a
// program. There is none for a program with another name, beside which the installer would
// put a second one.
func updateCommand(program string) string {
	program = resolved(program)
	if filepath.Base(program) != "wallfacer" {
		return ""
	}
	into := ""
	if folder := filepath.Dir(program); folder != resolved(usualFolder()) {
		into = "WALLFACER_INSTALL_DIR=" + quoted(folder) + " "
	}
	return "curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | " + into + "sh"
}

// usualFolder is where install.sh puts the program when it is not told another place.
func usualFolder() string {
	const forAll, mayWrite = "/usr/local/bin", 2
	if syscall.Access(forAll, mayWrite) == nil {
		return forAll
	}
	return filepath.Join(os.Getenv("HOME"), ".local/bin")
}

// resolved returns where a path leads, or the path itself when nothing is there.
func resolved(path string) string {
	if at, err := filepath.EvalSymlinks(path); err == nil {
		return at
	}
	return path
}

func quoted(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }
