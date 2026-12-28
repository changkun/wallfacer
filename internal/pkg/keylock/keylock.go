// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package keylock has one lock for each of many things, such as tasks or repositories.
package keylock

import "sync"

// Locks are the locks of things that are told apart by a key. The zero value is ready.
type Locks[K comparable] struct {
	mu   sync.Mutex
	used map[K]*lock
}

type lock struct {
	sync.Mutex
	users int // who hold it or wait for it
}

// Lock waits until nobody else holds the lock of a key, and returns what gives it back.
func (l *Locks[K]) Lock(key K) (unlock func()) {
	l.mu.Lock()
	one := l.used[key]
	if one == nil {
		if l.used == nil {
			l.used = map[K]*lock{}
		}
		one = &lock{}
		l.used[key] = one
	}
	one.users++
	l.mu.Unlock()
	one.Lock()
	return func() {
		one.Unlock()
		l.mu.Lock()
		defer l.mu.Unlock()
		if one.users--; one.users == 0 {
			delete(l.used, key)
		}
	}
}
