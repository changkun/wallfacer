// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package testwait bounds what tests wait for.
package testwait

import (
	"testing"
	"time"
)

// Limit bounds a wait. It is only reached when something is wrong, so it is
// long enough for a busy machine that runs many tests at the same time.
const Limit = 30 * time.Second

// Closed waits until ch is closed, or has a value, and fails the test when that
// does not happen.
func Closed[T any](t testing.TB, ch <-chan T) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(Limit):
		t.Fatalf("still waiting after %v", Limit)
	}
}

// For is [Until] where the line that waits says enough.
func For(t testing.TB, holds func() bool) {
	t.Helper()
	Until(t, holds, "it")
}

// Until waits until a condition holds.
func Until(t testing.TB, holds func() bool, what string) {
	t.Helper()
	for end := time.Now().Add(Limit); !holds(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still waiting for %s after %v", what, Limit)
			return
		}
	}
}

// Tick waits until the clock shows a later time than now. Two things that are made one after the
// other have the same time without it where the clock moves in steps, which are up to 16 milliseconds
// long on Windows.
func Tick(t testing.TB) {
	t.Helper()
	start := time.Now()
	Until(t, func() bool {
		now := time.Now() // its two readings, which are compared before and after a time was stored
		return now.After(start) && now.Round(0).After(start.Round(0))
	}, "the clock")
}
