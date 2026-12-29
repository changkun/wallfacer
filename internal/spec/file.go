// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// An UnreadableError is returned for a spec whose header cannot be read.
type UnreadableError struct {
	Path string
	Err  error
}

func (e *UnreadableError) Error() string { return fmt.Sprintf("read %s: %v", e.Path, e.Err) }
func (e *UnreadableError) Unwrap() error { return e.Err }

// A StatusError is returned for a change of status that the lifecycle of a spec
// does not have.
type StatusError struct {
	Path     string
	From, To Status
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: a spec that is %s cannot become %s", e.Path, e.From, e.To)
}

// A File is a spec of a workspace folder. The methods that change it commit the
// change, when the place has versions.
type File struct {
	Place
	Path string // its address in the place, which is the same after the spec is archived
	Abs  string // where the file is now
}

// Find looks for the spec at path, live or archived, in the places in turn. A path that leads
// out of a place is not found.
func Find(places []Place, path string) (File, bool) {
	for _, place := range places {
		address := place.Address(path)
		for _, candidate := range slices.Compact([]string{address, ArchivePath(address)}) {
			if abs, found := place.find(candidate); found {
				return File{Place: place, Path: address, Abs: abs}, true
			}
		}
	}
	return File{}, false
}

// Read parses the file.
func (f File) Read() (*Spec, error) {
	s, err := ParseFile(f.Abs)
	if err != nil {
		return nil, &UnreadableError{f.Path, err}
	}
	return s, nil
}

// Title returns what the spec is called. One that cannot be read has the name of its file.
func (f File) Title() string {
	if s, err := f.Read(); err == nil && s.Title != "" {
		return s.Title
	}
	return strings.TrimSuffix(path.Base(f.Path), ".md")
}

// SetStatus gives the spec another status. from lists the statuses this is
// allowed from; without it, the lifecycle decides.
func (f File) SetStatus(ctx context.Context, to Status, from ...Status) error {
	defer changing.Lock(f.Folder)()
	s, err := f.Read()
	if err != nil {
		return err
	}
	if !StatusMachine.CanTransition(s.Status, to) || (len(from) > 0 && !slices.Contains(from, s.Status)) {
		return &StatusError{f.Path, s.Status, to}
	}
	return f.change(ctx, "mark "+string(to), f.with(map[string]any{"status": string(to)}))
}

// Validate marks the spec as validated. It returns a [MissingDependencyError] for one whose
// dependencies cannot be found in its folder, in others, or beside them.
func (f File) Validate(ctx context.Context, others []Place) error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if StatusMachine.CanTransition(s.Status, StatusValidated) {
		if err := f.checkDependencies(others, s); err != nil {
			return err
		}
	}
	return f.SetStatus(ctx, StatusValidated)
}

// ConfirmCurrent records that the spec was looked at today and still holds. It
// returns the status, which stays.
func (f File) ConfirmCurrent(ctx context.Context) (Status, error) {
	defer changing.Lock(f.Folder)()
	s, err := f.Read()
	if err != nil {
		return "", err
	}
	return s.Status, f.change(ctx, "dismiss stale candidate", f.with(nil))
}

// CompleteUnchecked ends the test of a spec without a verdict on what was built,
// and says so in its outcome.
func (f File) CompleteUnchecked(ctx context.Context) error {
	defer changing.Lock(f.Folder)()
	s, err := f.Read()
	if err != nil {
		return err
	}
	if s.Status != StatusTesting {
		return &StatusError{f.Path, s.Status, StatusComplete}
	}
	return f.change(ctx, "mark complete (drift check skipped)",
		f.tested(StatusComplete, "**Drift: skipped** (override)\n\nMarked complete without a drift check."))
}

// tested ends the test of a spec with a status and an outcome.
func (f File) tested(status Status, outcome string) turn {
	header := f.endTest(status)
	return turn{f, func(text string) (string, error) {
		text, err := header.text(text)
		if err != nil {
			return "", err
		}
		return withOutcome(text, outcome)
	}}
}

// endTest gives a spec the status that follows from its test.
func (f File) endTest(status Status) turn {
	return f.with(map[string]any{"status": string(status), "implementation_commit": nil, "testing_pending": nil})
}

// ErrOpenBelow means that a spec below this one is not complete.
var ErrOpenBelow = errors.New("a spec below this one is not complete")

// CanFinish reports whether the status of the spec allows to finish it. One that is complete
// already can be, because what came of it may be written down later.
func (s *Spec) CanFinish() bool {
	return s.Status == StatusValidated || s.Status == StatusTesting || s.Status == StatusComplete
}

// CheckFinish returns why the spec cannot be finished now, or nil.
func (f File) CheckFinish() error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if !s.CanFinish() {
		return &StatusError{f.Path, s.Status, StatusComplete}
	}
	tree, err := f.Tree()
	if err != nil {
		return err
	}
	if node, found := tree.All[f.Path]; found && !node.IsLeaf && hasIncompleteLeaf(node) {
		return ErrOpenBelow
	}
	return nil
}

// Finish makes the spec complete because its outcome was written. Who wrote that has
// looked at what was built, which is all that a spec is in testing for. The change is not
// committed: that is for the caller, together with the outcome.
func (f File) Finish() (Change, error) {
	defer changing.Lock(f.Folder)()
	if err := f.CheckFinish(); err != nil {
		return Change{}, err
	}
	c := Change{place: f.Place, turns: []turn{f.endTest(StatusComplete)}}
	return c, c.write()
}

// Adopt gives a plain document the header of a drafted spec.
func (f File) Adopt(ctx context.Context) error {
	defer changing.Lock(f.Folder)()
	header := ScaffoldOptions{Place: f.Place, Now: time.Now()} //nolint:contextcheck // see authorIn
	return f.change(ctx, "adopt spec frontmatter", turn{f, func(text string) (string, error) {
		return withHeader(text, f.Path, header)
	}})
}

// change makes a change to this spec alone and commits it. what says what was done. The caller
// holds [changing].
func (f File) change(ctx context.Context, what string, t turn) error {
	c := Change{place: f.Place, turns: []turn{t}}
	if err := c.write(); err != nil {
		return err
	}
	c.commit(ctx, f.Path+": "+what)
	return nil
}

// at is where the file is now, as an address: that of an archived spec is in the archive.
func (f File) at() string { return f.Address(f.Abs) }
