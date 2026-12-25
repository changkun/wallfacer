// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// kept is a value that a JSON file keeps. Nobody else writes the file while the
// server runs. T is replaced as a whole and never changed in place, so what view
// gives stays as it is.
type kept[T any] struct {
	path string

	mu    sync.Mutex
	value T
	read  bool
}

// view returns the value. A file that cannot be read is an error each time, and is
// not taken for an empty one: the next change would write over it.
func (k *kept[T]) view() (T, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.value, k.load()
}

// load reads the file once. The caller holds mu.
func (k *kept[T]) load() error {
	if k.read {
		return nil
	}
	raw, err := os.ReadFile(k.path)
	if errors.Is(err, os.ErrNotExist) {
		k.read = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(k.path), err)
	}
	var value T
	if err := json.Unmarshal(raw, &value, jsonopt.Read); err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(k.path), err)
	}
	k.value, k.read = value, true
	return nil
}

// change puts what fn makes of the value in its place, once it is saved.
func (k *kept[T]) change(fn func(T) (T, error)) error {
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
		return fmt.Errorf("save %s: %w", filepath.Base(k.path), err)
	}
	if err := os.MkdirAll(filepath.Dir(k.path), 0o700); err != nil {
		return fmt.Errorf("save %s: %w", filepath.Base(k.path), err)
	}
	if err := atomicfile.Write(k.path, raw, 0o600); err != nil {
		return fmt.Errorf("save %s: %w", filepath.Base(k.path), err)
	}
	k.value = value
	return nil
}
