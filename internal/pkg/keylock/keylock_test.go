// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package keylock_test

import (
	"context"
	"errors"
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

func TestLockWithin_StopsWaiting(t *testing.T) {
	var locks keylock.Locks[string]
	enough := errors.New("enough")
	ctx, stop := context.WithCancelCause(t.Context())
	unlock, err := locks.LockWithin(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	stop(enough)
	if _, err := locks.LockWithin(ctx, "a"); !errors.Is(err, enough) {
		t.Errorf("waited until %v", err)
	}
	unlock()
	locks.Lock("a")() // who has stopped waiting does not get it
}
