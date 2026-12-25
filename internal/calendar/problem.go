// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"context"
	"errors"
	"time"
)

// A ProblemCode says why the calendars of an account cannot be read. The console has a
// sentence for each.
//
//ts:export CalendarProblemCode
type ProblemCode string

// The problems.
const (
	Unreachable  ProblemCode = "unreachable"    // no answer, or one that says that the service has a fault
	Refused      ProblemCode = "refused"        // the address leads to nothing any more, or is not accepted
	NotACalendar ProblemCode = "not_a_calendar" // the address leads to something else
	TooLarge     ProblemCode = "too_large"      // the file has more than is read
	LocalNetwork ProblemCode = "local_network"  // the address leads into the network of this computer
	Limited      ProblemCode = "limited"        // the service wants fewer requests
	Ended        ProblemCode = "ended"          // the service has ended the connection
	NotAsked     ProblemCode = "not_asked"      // macOS was not asked for the program in which wallfacer runs
	NotPermitted ProblemCode = "not_permitted"  // macOS does not let that program read calendars
	WriteOnly    ProblemCode = "write_only"     // macOS lets it only add events
	NoAnswer     ProblemCode = "no_answer"      // nobody has answered the question of macOS or Google
	Denied       ProblemCode = "denied"         // the person did not allow everything that Google asked for
	BadApp       ProblemCode = "bad_app"        // Google does not know the app, or its secret is another one
	APIOff       ProblemCode = "api_off"        // the app of the person is not set up to read calendars
	NotKept      ProblemCode = "not_kept"       // what is needed to read them is not on this computer any more
	Failed       ProblemCode = "failed"         // anything else; the log of the server has it
)

// A Problem is an account whose calendars could not be read the last time.
//
//ts:export CalendarProblem
type Problem struct {
	Account string      `json:"account"` // its ID
	Name    string      `json:"name"`    // of the account
	Code    ProblemCode `json:"code"`
	Since   time.Time   `json:"since"` // when it began
}

// An Error is an error with the problem that it is for the person.
type Error struct {
	Code ProblemCode
	Err  error // for the log
}

func (e *Error) Error() string { return e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

// CodeOf returns the problem that err is.
func CodeOf(err error) ProblemCode {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Unreachable
	}
	return Failed
}
