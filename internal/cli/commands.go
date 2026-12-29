// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"flag"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// started is how a server was started. Its console shows commands that act on this one, and a
// person types them in a terminal that need not have its folder or its variables.
type started struct {
	program string // as a terminal finds it
	place   backup.Place
	usual   bool     // a command finds the place without a flag
	flags   []string // of `run`, without those for the place and the address
}

// startedWith returns how the program that was called by name was started, with the flags of
// `run` that were read. configDir is where it looks when it is told no other place.
func startedWith(name string, run *flag.FlagSet, configDir string, at backup.Place) started {
	s := started{program: name, place: at, usual: at == placeOf(configDir, "", "", "") && at == placeIn(usualFolders().InUse(), "", "")}
	if filepath.Base(name) != name {
		s.program = whole(name)
	}
	run.Visit(func(f *flag.Flag) {
		switch value := f.Value.String(); {
		case slices.Contains([]string{"addr", "home", "data", "env-file"}, f.Name):
		case value == "true":
			s.flags = append(s.flags, "-"+f.Name)
		default:
			s.flags = append(s.flags, "-"+f.Name+"="+value)
		}
	})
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

// OnNetwork returns the command that starts this one so that other computers reach it.
func (s started) OnNetwork(port int) string {
	return s.line("run", slices.Concat([]string{"-addr", net.JoinHostPort("", strconv.Itoa(port))}, s.placeFlags(), s.flags)...)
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
