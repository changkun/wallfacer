// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A State is how far the agents are with a pull request.
//
//ts:export PullReadingState
type State string

// The states of a reading.
const (
	Looking  State = "looking"  // one looks for faults
	Checking State = "checking" // another one checks them
	Done     State = "done"
	Failed   State = "failed"
)

// A Reading is what agents have found in a pull request, or how far they are.
//
//ts:export PullReading
type Reading struct {
	Head  string    `json:"head"` // the commit that they read
	State State     `json:"state"`
	Since time.Time `json:"since"`
	// Problem is why it failed, or why the findings of one that is done were not checked.
	Problem  ask.Problem `json:"problem,omitempty"`
	Summary  string      `json:"summary"`
	Findings []Finding   `json:"findings"` // the worst first
	Refuted  int         `json:"refuted"`  // how many more did not stand the check
}

// atWork reports whether an agent reads.
func (r Reading) atWork() bool { return r.State == Looking || r.State == Checking }

// ErrAtWork is that agents read the pull request already.
var ErrAtWork = errors.New("the pull request is being read already")

// A Shelf keeps the last reading of each pull request, in one folder.
type Shelf struct{ dir string }

// Of returns the readings of the workspace whose data are in the folder data.
func Of(data string) Shelf { return Shelf{dir: filepath.Join(data, "pull-reviews")} }

// changing makes looking at a reading and writing it again one step.
var changing sync.Mutex

// A Pull names a pull request.
type Pull struct {
	Repository string // "owner/name", in which neither has a "+"
	Number     int
}

func (s Shelf) file(p Pull) string {
	return filepath.Join(s.dir, fmt.Sprintf("%s+%d.json", strings.ToLower(strings.ReplaceAll(p.Repository, "/", "+")), p.Number))
}

// Get returns the reading of a pull request, or nil when there is none.
func (s Shelf) Get(p Pull) (*Reading, error) {
	r, err := read(s.file(p))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return r, err
}

func read(file string) (*Reading, error) {
	text, err := wholefile.Read(file)
	if err != nil {
		return nil, err
	}
	var r Reading
	if err := json.Unmarshal(text, &r, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("read what was found in a pull request: %w", err)
	}
	return &r, nil
}

func write(file string, r Reading) error {
	if r.Findings == nil {
		r.Findings = []Finding{}
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), wholefile.WriteJSON(file, r, 0o600)); err != nil {
		return fmt.Errorf("keep what was found in a pull request: %w", err)
	}
	return nil
}

// Begin says that agents read a pull request from now on, up to the commit head. [Shelf.Fill]
// has to follow. What they found before goes.
func (s Shelf) Begin(p Pull, head string) (Reading, error) {
	changing.Lock()
	defer changing.Unlock()
	if last, err := read(s.file(p)); err == nil && last.atWork() {
		return *last, ErrAtWork
	}
	r := Reading{Head: head, State: Looking, Since: time.Now()}
	return r, write(s.file(p), r)
}

// Remove removes the reading of a pull request, if there is one. Agents who are at it stop.
func (s Shelf) Remove(p Pull) error {
	changing.Lock()
	defer changing.Unlock()
	if err := os.Remove(s.file(p)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Agents are those who read a pull request.
type Agents struct {
	Finder  ask.Agent
	Checker ask.Agent
}

var errRemoved = errors.New("nobody waits for the reading any more")

// goOn writes how far a reading is that began at a time. When it was removed, or removed and
// begun again, it writes nothing.
func (s Shelf) goOn(p Pull, begun time.Time, r Reading) error {
	changing.Lock()
	defer changing.Unlock()
	there, err := read(s.file(p))
	if errors.Is(err, fs.ErrNotExist) || err == nil && !there.Since.Equal(begun) {
		return errRemoved
	}
	return errors.Join(err, write(s.file(p), r))
}

// Fill has agents read a pull request after [Shelf.Begin]. When it fails, the reading says
// why, and the error is for the log. It ends without one when the reading is removed.
func (s Shelf) Fill(ctx context.Context, p Pull, subject func(context.Context) (Subject, error), agents Agents) error {
	err := s.fill(ctx, p, subject, agents)
	if errors.Is(err, errRemoved) {
		return nil
	}
	return err
}

func (s Shelf) fill(ctx context.Context, p Pull, subject func(context.Context) (Subject, error), agents Agents) error {
	r, err := read(s.file(p))
	if errors.Is(err, fs.ErrNotExist) {
		return errRemoved
	}
	if err != nil {
		return err
	}
	begun := r.Since
	report, err := func() (Report, error) {
		about, err := subject(ctx)
		if err != nil {
			return Report{}, err
		}
		return Read(ctx, about, agents.Finder, agents.Checker, func() error {
			r.State = Checking
			return s.goOn(p, begun, *r)
		})
	}()
	r.Since = time.Now()
	if err != nil {
		r.State, r.Problem = Failed, ask.ProblemOf(err)
		return errors.Join(err, s.goOn(p, begun, *r))
	}
	r.State, r.Summary, r.Findings, r.Refuted = Done, report.Summary, report.Findings, report.Refuted
	if report.Unchecked != nil {
		r.Problem = ask.ProblemOf(report.Unchecked)
	}
	return errors.Join(report.Unchecked, s.goOn(p, begun, *r))
}

// kept is for how long a reading stays.
const kept = 60 * 24 * time.Hour

// Tidy says in every reading at which agents were at work that this has ended, and removes the
// old ones. No agent may be at work.
func (s Shelf) Tidy(now time.Time) error {
	changing.Lock()
	defer changing.Unlock()
	files, err := filepath.Glob(filepath.Join(s.dir, "*.json"))
	if err != nil {
		return err
	}
	var errs []error
	for _, file := range files {
		r, err := read(file)
		switch {
		case err != nil:
			errs = append(errs, err)
		case now.Sub(r.Since) > kept:
			errs = append(errs, os.Remove(file))
		case r.atWork():
			r.State, r.Problem, r.Since = Failed, ask.Interrupted, now
			errs = append(errs, write(file, *r))
		}
	}
	return errors.Join(errs...)
}
