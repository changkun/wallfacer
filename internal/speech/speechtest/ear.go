// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speechtest

import (
	"context"
	"errors"
	"sync"

	"latere.ai/x/wallfacer/internal/speech"
)

// An Ear is a listener without a program or a service. It writes down the tones.
type Ear struct {
	Untimed bool // it says only what it heard, as a service does
	// Before is called before it listens for the nth time, counted from 1. Its error is
	// the answer.
	Before func(n int) error

	mu    sync.Mutex
	hints []speech.Hint
}

// Timed says whether the lines have times.
func (e *Ear) Timed() bool { return !e.Untimed }

// Listen returns a line for each tone, as in "Tone 440.".
func (e *Ear) Listen(ctx context.Context, sound speech.Wave, hint speech.Hint) ([]speech.Line, error) {
	e.mu.Lock()
	e.hints = append(e.hints, hint)
	n := len(e.hints)
	e.mu.Unlock()
	if e.Before != nil {
		if err := e.Before(n); err != nil {
			return nil, err
		}
	}
	lines := heard(sound)
	if !e.Untimed {
		return lines, ctx.Err()
	}
	return []speech.Line{{Text: textOf(lines)}}, ctx.Err()
}

// Hints returns the hint of each time that it listened.
func (e *Ear) Hints() []speech.Hint {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hints
}

// Problem is an error with a problem.
func Problem(p speech.Problem) error { return &speech.Error{Problem: p, Err: errors.New("no")} }
