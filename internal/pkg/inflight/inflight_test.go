// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package inflight_test

import (
	"slices"
	"testing"
	"testing/synctest"

	"latere.ai/x/wallfacer/internal/pkg/inflight"
)

func TestGroup_NamesWhatIsRunning(t *testing.T) {
	var g inflight.Group
	is := func(want ...string) {
		t.Helper()
		if got := g.Pending(); !slices.Equal(got, want) {
			t.Errorf("%q is running, want %q", got, want)
		}
	}
	is()
	for _, name := range []string{"sync", "clean", "sync"} {
		if !g.Add(name) {
			t.Fatalf("%s is refused", name)
		}
	}
	is("clean", "sync×2")
	g.Done("sync")
	is("clean", "sync")
	g.Done("clean")
	g.Done("sync")
	is()
	g.Wait()
}

func TestGroup_WaitsForAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g inflight.Group
		release, waited := make(chan struct{}), false
		for range 2 {
			g.Go("work", func() { <-release })
		}
		go func() {
			g.Wait()
			waited = true
		}()
		synctest.Wait()
		if waited {
			t.Fatal("the wait has ended before the work")
		}
		release <- struct{}{}
		synctest.Wait()
		if waited {
			t.Fatal("the wait has ended with the first of two")
		}
		release <- struct{}{}
		synctest.Wait()
		if got := g.Pending(); !waited || len(got) > 0 {
			t.Errorf("all has ended: waited = %v, still running are %q", waited, got)
		}
	})
}

// Whoever has not looked whether the work was refused says that it has ended all the same.
func TestGroup_RefusesWorkOnceSomebodyWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var g inflight.Group
		g.Add("early")
		go g.Wait()
		synctest.Wait()
		if g.Add("late") || g.Go("late", func() { t.Error("late work has begun") }) {
			t.Error("late work is taken")
		}
		g.Done("late")
		if got := g.Pending(); !slices.Equal(got, []string{"early"}) {
			t.Errorf("%q is running, want the early work", got)
		}
		g.Done("early")
	})
}
