// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package awake keeps the computer from going to sleep by itself while agents work, also when
// nobody uses it. The screen may still turn off, and a computer whose lid is closed sleeps as
// it always does.
package awake

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
)

// ErrNotHere says that nothing on this computer can keep it awake.
var ErrNotHere = errors.New("this computer has nothing to keep it awake with")

// A Hold keeps the computer awake until it is released, or until it ends by itself
// because the program behind it was stopped.
type Hold interface {
	Release()
	Ended() <-chan struct{}
}

// When is how long the computer is kept awake.
//
//ts:export AwakeWhen
type When string

// The computer is kept awake while an agent works, unless somebody has set something else.
const (
	WhileWorking When = "working"
	Always       When = "always" // as long as the server runs
	Never        When = "never"
)

// UnmarshalText refuses what is none of them.
func (w *When) UnmarshalText(text []byte) error {
	switch When(text) {
	case WhileWorking, Always, Never:
		*w = When(text)
		return nil
	}
	return fmt.Errorf("a computer is kept awake %q, %q or %q, not %q", WhileWorking, Always, Never, text)
}

const (
	// lookEvery is how often [Keeper.Follow] looks for agents. A computer that has just been
	// used takes longer than that to go to sleep.
	lookEvery = 5 * time.Second
	// between is how long the computer stays awake after the last agent. The steps of a task
	// follow each other within it, and a computer that nobody has used for an hour could go
	// to sleep in between.
	between = 2 * time.Minute
)

// A Keeper keeps the computer awake when it should be. The zero value is for a computer that
// cannot be kept awake.
type Keeper struct {
	start func() (Hold, error)

	mu      sync.Mutex
	when    When // empty until [Keeper.Keep]: never
	working bool
	held    Hold
	refused bool // and not asked again before the next work
}

// NewKeeper returns a Keeper that gets its holds from start; see [System].
func NewKeeper(start func() (Hold, error)) *Keeper { return &Keeper{start: start} }

// Keep sets when the computer is kept awake. It fails only for [Always] where that is not
// possible, and then changes nothing.
func (k *Keeper) Keep(when When) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if when == Always {
		if err := k.hold(); err != nil {
			return err
		}
	}
	k.when = when
	k.apply()
	return nil
}

// Follow keeps the computer awake for the agents until ctx ends. The function reports whether
// one works now.
func (k *Keeper) Follow(ctx context.Context, works func() bool) {
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	var last time.Time
	for {
		if works() {
			last = time.Now()
		}
		k.mu.Lock()
		k.working = !last.IsZero() && time.Since(last) < between
		k.apply()
		k.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-look.C:
		}
	}
}

// Awake reports whether the computer is kept awake now.
func (k *Keeper) Awake() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.awake()
}

// apply holds the computer awake or lets go of it, as it should be now. A hold that somebody
// else has ended is taken again.
func (k *Keeper) apply() {
	if k.when != Always && (k.when != WhileWorking || !k.working) {
		k.refused = false
		if k.held != nil {
			k.held.Release()
			k.held = nil
		}
		return
	}
	if k.refused {
		return
	}
	if err := k.hold(); err != nil {
		k.refused = true
		logger.Main.Info("the computer may go to sleep while agents work", "reason", err)
	}
}

func (k *Keeper) hold() error {
	if k.awake() {
		return nil
	}
	if k.start == nil {
		return ErrNotHere
	}
	held, err := k.start()
	if err != nil {
		return err
	}
	k.held = held
	return nil
}

func (k *Keeper) awake() bool {
	if k.held == nil {
		return false
	}
	select {
	case <-k.held.Ended():
		return false
	default:
		return true
	}
}
