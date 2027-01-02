// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package production asks what is wrong with the app that its users have. A workspace
// names the sources: an address that has to answer, a service that collects errors, or a
// command that prints them. All answer the same question, and nothing is written to them.
//
// The package knows nothing of tasks and releases. What an error has to do with them is
// put together in package shipping.
package production

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/place"
)

// A Kind is what a source is.
//
//ts:export ProductionKind
type Kind string

// The kinds of a source.
const (
	Address Kind = "address" // has to answer
	Sentry  Kind = "sentry"  // the service Sentry, or one that copies its interface
	Command Kind = "command" // prints what is wrong
)

// A Source says what is wrong in production. The key of a service is not part of it.
//
//ts:export ProductionSource
type Source struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
	// Address is what has to answer, or the server of a service. It is empty for the
	// public one.
	Address string `json:"address,omitzero"`
	// Organization is the name of it in the address of the service. Project and
	// Environment are optional and narrow it.
	Organization string `json:"organization,omitzero"`
	Project      string `json:"project,omitzero"`
	Environment  string `json:"environment,omitzero"`
	// Command runs in Folder, which is a folder of the workspace.
	Command string `json:"command,omitzero"`
	Folder  string `json:"folder,omitzero"`
	// Since is when it was connected. What was wrong before is not new.
	Since time.Time `json:"since"`
}

// A Fault is something that is wrong in production. The console calls it an error.
//
// Its texts were written by strangers: an error can hold what a user has typed.
//
//ts:export ProductionFault
type Fault struct {
	ID    string `json:"id"` // unique within its source
	Title string `json:"title"`
	// At are the places in the code as "file:line", the innermost first.
	At     []string  `json:"at"`
	Count  int       `json:"count"`  // how often it happened, or 0 when nobody counts
	People int       `json:"people"` // how many it happened to, or 0 when that is not known
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
	// Release is what the source calls the first version that has it, or empty.
	Release string `json:"release"`
	URL     string `json:"url"` // its page at the source, or empty
}

// A Problem is why a source does not say what is wrong.
//
//ts:export ProductionProblem
type Problem string

// The problems of a source.
const (
	NoAnswer  Problem = "no_answer"  // it cannot be reached
	Refused   Problem = "refused"    // the key is wrong, or may not read this
	NotFound  Problem = "not_found"  // there is no such organization or project
	Limited   Problem = "limited"    // it takes no question for a while
	NotRead   Problem = "not_read"   // the answer is not what it should be
	Failed    Problem = "failed"     // the command ended with a code
	TooSlow   Problem = "too_slow"   // the command did not end in time
	NoCommand Problem = "no_command" // it cannot be started, for example without its folder
)

// A SourceError is a [Problem] with its cause.
type SourceError struct {
	Problem Problem
	// Again is the time from which the source takes questions, when it says so.
	Again time.Time
	// Said is the end of what a command printed.
	Said string
	err  error
}

func (e *SourceError) Error() string { return fmt.Sprintf("%s: %v", e.Problem, e.err) }

// Unwrap returns the cause.
func (e *SourceError) Unwrap() error { return e.err }

func problem(p Problem, format string, args ...any) *SourceError {
	return &SourceError{Problem: p, err: fmt.Errorf(format, args...)}
}

// ProblemOf returns the problem in err, or "" without one.
func ProblemOf(err error) Problem {
	if err == nil {
		return ""
	}
	if of, ok := errors.AsType[*SourceError](err); ok {
		return of.Problem
	}
	return NoAnswer
}

// SaidIn returns what a command had to say when it failed with err, or "".
func SaidIn(err error) string {
	if of, ok := errors.AsType[*SourceError](err); ok {
		return of.Said
	}
	return ""
}

// A FieldError says which field of a source cannot be used, by its name in JSON.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return "production: the " + e.Field + " cannot be used" }

// A reader asks one source, for one question at a time.
type reader interface {
	// try returns what is wrong when the source is connected, or why it cannot be.
	try(ctx context.Context) ([]Fault, error)
	// read returns all that is wrong now. A fault has no First when the source does not
	// say when it began.
	read(ctx context.Context) ([]Fault, error)
	// more returns a fault of the last answer with all that the source knows.
	more(ctx context.Context, f Fault) (Fault, error)
}

// tidied returns the source as a person means it, or a [FieldError].
func (s Source) tidied() (Source, error) {
	for _, field := range []*string{&s.Address, &s.Organization, &s.Project, &s.Environment, &s.Command, &s.Folder} {
		*field = strings.TrimSpace(*field)
	}
	switch s.Kind {
	case Address:
		return Source{ID: s.ID, Kind: s.Kind, Since: s.Since, Address: s.Address}, checkAddress(s.Address)
	case Sentry:
		return s.asSentry()
	case Command:
		if s.Command == "" {
			return s, &FieldError{"command"}
		}
		return Source{ID: s.ID, Kind: s.Kind, Since: s.Since, Command: s.Command, Folder: s.Folder}, nil
	}
	return s, &FieldError{"kind"}
}

// reader returns what asks the source. key is that of a service, and a command runs in the
// place.
func (s Source) reader(key string, in place.Commands) reader {
	switch s.Kind {
	case Sentry:
		return sentry{Source: s, key: key}
	case Command:
		return command{s, in}
	}
	return &address{Source: s}
}
