// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package keylock_test

import (
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/keylock"
)

func TestLocks_OneAtATimeForAKey(t *testing.T) {
	var locks keylock.Locks[string]
	count := 0
	var all sync.WaitGroup
	for range 50 {
		all.Go(func() {
			for range 100 {
				unlock := locks.Lock("a")
				count++ // the race detector sees two at once
				unlock()
			}
		})
	}
	all.Wait()
	if count != 5000 {
		t.Errorf("%d times, want 5000", count)
	}
}

func TestLocks_AnotherKeyDoesNotWait(*testing.T) {
	var locks keylock.Locks[string]
	a := locks.Lock("a")
	locks.Lock("b")() // which would never come back
	a()
	locks.Lock("a")()
}
