// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"io"
)

// Commands are other command lines that a person has written for a project: what starts its app, and
// what prints what is wrong with it. The error of one that has run to its end is an [*Exited], and
// when the end of ctx has ended one it is the cause of that. Any other says why it has not run.
type Commands interface {
	// Serve runs a program of an app for as long as it wants, and writes what it prints to out, as it
	// comes. starts is called when nothing is missing for it, before it prints anything. At the end of
	// ctx the program is asked to end, and is stopped when it does not. Nothing that it has started
	// goes on after Serve has returned.
	Serve(ctx context.Context, program Program, starts func(), out io.Writer) error
	// Print runs a command line in a folder and returns what it prints, also when it fails. The end of
	// ctx stops it with everything that it has started.
	Print(ctx context.Context, folder, line string, most Most) (Printed, error)
	// FreePorts returns a port that nobody uses for each of those that are wanted: that one where it is
	// free, and else any, as it does for 0. All are different. It is 0 where none was to be had.
	FreePorts(ctx context.Context, wanted []int) []int
}

// A Program is one of those that make an app.
type Program struct {
	Line   string // its command line
	Folder string // of the workspace
	Copy   string // that of a task, in which the program runs, and else the folder itself
	Within string // the folder below it in which it runs, with slashes, or empty
	// Variables is a file with variables for the program, or empty. A path that is not complete begins
	// at Within in Folder, because a copy has no file that git ignores.
	Variables string
	// Env has more variables. They win over those of the file.
	Env map[string]string
}

// Most is how much of what a command prints is kept, in bytes. The end of what is longer is missing.
type Most struct{ Out, Said int }

// Printed is what a command has printed.
type Printed struct {
	Out  []byte
	Said []byte // its second output, where it says what it has to say about the first
	Cut  bool   // the end of Out is missing
}

// Exited is how a command has ended that has not ended well.
type Exited struct {
	// Code is that of its exit, and -1 when something has ended it. It is 0 when the command itself has
	// ended well, and something that it has left behind kept its output open until that was given up.
	Code int
	Text string // the same in words
}

func (e *Exited) Error() string { return e.Text }
