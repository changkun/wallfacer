// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package inflight counts work in the background by name, so that whoever waits for its end can
// say what is still running.
package inflight

import (
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Group is a [sync.WaitGroup] whose work has names. The zero value is ready. The first Wait closes
// it: work that would begin later is refused, because nobody waits for it any more.
type Group struct {
	mu      sync.Mutex
	running map[string]int
	closed  bool
	all     sync.WaitGroup
}

// Add counts work that is about to begin, until Done is called with the same name. It is false when
// the group is closed, and then the work must not begin.
func (g *Group) Add(name string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	if g.running == nil {
		g.running = map[string]int{}
	}
	g.running[name]++
	g.all.Add(1)
	return true
}

// Done says that work has ended. For work that Add has refused it does nothing.
func (g *Group) Done(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch g.running[name] {
	case 0:
		return
	case 1:
		delete(g.running, name)
	default:
		g.running[name]--
	}
	g.all.Done()
}

// Go runs fn in a goroutine that the group counts. It is false when the group is closed, and then fn
// is not called.
func (g *Group) Go(name string, fn func()) bool {
	if !g.Add(name) {
		return false
	}
	go func() {
		defer g.Done(name)
		fn()
	}()
	return true
}

// Wait closes the group and returns when all of its work has ended.
func (g *Group) Wait() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.all.Wait()
}

// Pending names the work that has not ended, sorted. Several of one name are one entry, such as
// "sync×2".
func (g *Group) Pending() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	names := make([]string, 0, len(g.running))
	for _, name := range slices.Sorted(maps.Keys(g.running)) {
		if n := g.running[name]; n > 1 {
			name = fmt.Sprintf("%s×%d", name, n)
		}
		names = append(names, name)
	}
	return names
}
