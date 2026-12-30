// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package bell_test

import (
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/bell"
)

// signals takes what is in a channel now.
func signals(changed <-chan struct{}) (n int) {
	for {
		select {
		case <-changed:
			n++
		default:
			return n
		}
	}
}

func TestBell(t *testing.T) {
	var b bell.Bell
	b.Ring() // nobody is there
	one, stopOne := b.Watch()
	other, stopOther := b.Watch()
	defer stopOther()
	if a, b := signals(one), signals(other); a != 0 || b != 0 {
		t.Errorf("before a change there are %d and %d signals", a, b)
	}
	b.Ring()
	if n := signals(one); n != 1 {
		t.Errorf("after a change there are %d signals, want 1", n)
	}
	b.Ring()
	b.Ring()
	if a, b := signals(one), signals(other); a != 1 || b != 1 {
		t.Errorf("after several changes there are %d and %d signals, want one for each", a, b)
	}
	b.Ring()
	stopOne()
	b.Ring()
	if a, b := signals(one), signals(other); a != 0 || b != 1 {
		t.Errorf("after one has stopped there are %d and %d signals, want 0 and 1", a, b)
	}
	stopOne()
}

func TestBell_OfSeveralGoroutines(*testing.T) {
	var b bell.Bell
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			for range 100 {
				changed, stop := b.Watch()
				b.Ring()
				<-changed
				stop()
			}
		})
	}
	all.Wait()
}
