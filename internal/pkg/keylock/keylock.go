// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package keylock has one lock for each of many things, such as tasks or repositories.
package keylock

import (
	"context"
	"sync"
)

// Locks are the locks of things that are told apart by a key. The zero value is ready.
type Locks[K comparable] struct {
	mu   sync.Mutex
	used map[K]*lock
}

type lock struct {
	held  chan struct{} // has one entry while somebody holds the lock
	users int           // who hold it or wait for it
}

// Lock waits until nobody else holds the lock of a key, and returns what gives it back.
func (l *Locks[K]) Lock(key K) (unlock func()) {
	one := l.use(key)
	one.held <- struct{}{}
	return func() { l.unlock(key, one) }
}

// LockWithin is Lock until ctx ends. The error is the cause of that.
func (l *Locks[K]) LockWithin(ctx context.Context, key K) (unlock func(), err error) {
	one := l.use(key)
	select {
	case one.held <- struct{}{}:
		return func() { l.unlock(key, one) }, nil
	case <-ctx.Done():
		l.leave(key, one)
		return nil, context.Cause(ctx)
	}
}

func (l *Locks[K]) use(key K) *lock {
	l.mu.Lock()
	defer l.mu.Unlock()
	one := l.used[key]
	if one == nil {
		if l.used == nil {
			l.used = map[K]*lock{}
		}
		one = &lock{held: make(chan struct{}, 1)}
		l.used[key] = one
	}
	one.users++
	return one
}

func (l *Locks[K]) unlock(key K, one *lock) {
	<-one.held
	l.leave(key, one)
}

func (l *Locks[K]) leave(key K, one *lock) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if one.users--; one.users == 0 {
		delete(l.used, key)
	}
}
