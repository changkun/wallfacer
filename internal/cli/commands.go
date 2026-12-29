// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// started is how a server was started. Its console shows commands that act on this one, and a
// person types them in a terminal that need not have its folder or its variables.
type started struct {
	program string // as a terminal finds it
	place   backup.Place
	usual   bool // a command finds the place without a flag
}

// startedWith returns how the program that was called by name was started. configDir is where
// it looks when it is told no other place.
func startedWith(name string, configDir string, at backup.Place) started {
	s := started{program: name, place: at, usual: at == placeOf(configDir, "", "", "") && at == placeIn(usualConfigDir(), "", "")}
	if filepath.Base(name) != name {
		s.program = whole(name)
	}
	return s
}

// Restore returns the command that puts a backup in the place of what is here. Without a file
// it has a word where the person writes one.
func (s started) Restore(file string) string {
	command := s.line("restore", s.placeFlags()...)
	if file == "" {
		return command + " <file>"
	}
	return command + " " + shell.Quoted(file)
}

// placeFlags returns the flags with which a command finds the place, whatever the variables of
// the terminal name.
func (s started) placeFlags() []string {
	if s.usual {
		return nil
	}
	flags, inConfig := []string{"-home", s.place.Config}, placeIn(s.place.Config, "", "")
	if s.place.Data != inConfig.Data {
		flags = append(flags, "-data", whole(s.place.Data))
	}
	if s.place.EnvFile != inConfig.EnvFile {
		flags = append(flags, "-env-file", whole(s.place.EnvFile))
	}
	return flags
}

func (s started) line(command string, args ...string) string {
	words := []string{shell.Quoted(s.program), command}
	for _, arg := range args {
		words = append(words, shell.Quoted(arg))
	}
	return strings.Join(words, " ")
}
