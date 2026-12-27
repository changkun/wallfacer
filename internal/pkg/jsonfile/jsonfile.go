// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package jsonfile keeps a value in a JSON file that a person can read.
package jsonfile

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Kept is a value that the JSON file at Path keeps, the zero one until it is there.
// Nobody else writes the file while the server runs. T is replaced as a whole and never
// changed in place, so what View gives stays as it is.
type Kept[T any] struct {
	Path string

	mu    sync.Mutex
	value T
	read  bool
}

// View returns the value. A file that cannot be read is an error each time, and is
// not taken for an empty one: the next change would write over it.
func (k *Kept[T]) View() (T, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.value, k.load()
}

// load reads the file once. The caller holds mu.
func (k *Kept[T]) load() error {
	if k.read {
		return nil
	}
	raw, err := wholefile.Read(k.Path)
	if errors.Is(err, os.ErrNotExist) {
		k.read = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(k.Path), err)
	}
	var value T
	if err := json.Unmarshal(raw, &value, jsonopt.Read); err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(k.Path), err)
	}
	k.value, k.read = value, true
	return nil
}

// Change puts what fn makes of the value in its place, once it is saved.
func (k *Kept[T]) Change(fn func(T) (T, error)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := k.load(); err != nil {
		return err
	}
	value, err := fn(k.value)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(value, jsonopt.Write)
	if err != nil {
		return fmt.Errorf("save %s: %w", filepath.Base(k.Path), err)
	}
	if err := os.MkdirAll(filepath.Dir(k.Path), 0o700); err != nil {
		return fmt.Errorf("save %s: %w", filepath.Base(k.Path), err)
	}
	if err := wholefile.Write(k.Path, raw, 0o600); err != nil {
		return fmt.Errorf("save %s: %w", filepath.Base(k.Path), err)
	}
	k.value = value
	return nil
}
