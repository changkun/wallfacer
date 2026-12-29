// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"sync"
	"sync/atomic"
)

// catalog holds a registry read from a folder. Readers take the current one
// without waiting; a registry never changes once it is published, so what a
// reader holds stays whole while the next one replaces it.
type catalog[T any] struct {
	load    func() (*T, error)
	changed func() // called after each new registry

	// reloading keeps a slow read of the folder from replacing the result of
	// a read that began after it.
	reloading sync.Mutex
	current   atomic.Pointer[T]
}

func newCatalog[T any](load func() (*T, error), fallback *T, changed func()) (*catalog[T], error) {
	c := &catalog[T]{load: load, changed: changed}
	c.current.Store(fallback)
	return c, c.reload()
}

func (c *catalog[T]) get() *T { return c.current.Load() }

// reload reads the folder again. When that fails the current registry stays.
func (c *catalog[T]) reload() error {
	c.reloading.Lock()
	defer c.reloading.Unlock()
	next, err := c.load()
	if err != nil {
		return err
	}
	c.current.Store(next)
	c.changed()
	return nil
}
