// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package awake keeps the computer from going to sleep by itself, so that agents work on
// while nobody uses it. The screen may still turn off, and a computer whose lid is closed
// sleeps as it always does.
package awake

import (
	"errors"
	"sync"
)

// ErrNotHere says that nothing on this computer can keep it awake.
var ErrNotHere = errors.New("this computer has nothing to keep it awake with")

// A Hold keeps the computer awake until it is released, or until it ends by itself
// because the program behind it was stopped.
type Hold interface {
	Release()
	Ended() <-chan struct{}
}

// A Keeper keeps the computer awake for as long as it is told to. The zero value is for a
// computer that cannot be kept awake.
type Keeper struct {
	start func() (Hold, error)

	mu   sync.Mutex
	held Hold
}

// NewKeeper returns a Keeper that gets its holds from start; see [System].
func NewKeeper(start func() (Hold, error)) *Keeper { return &Keeper{start: start} }

// Keep begins to keep the computer awake, or stops to.
func (k *Keeper) Keep(on bool) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	switch {
	case on && k.awake():
		return nil
	case on && k.start == nil:
		return ErrNotHere
	case on:
		held, err := k.start()
		if err != nil {
			return err
		}
		k.held = held
	case k.held != nil:
		k.held.Release()
		k.held = nil
	}
	return nil
}

// Awake reports whether the computer is kept awake now.
func (k *Keeper) Awake() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.awake()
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
