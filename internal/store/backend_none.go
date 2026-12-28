// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"io/fs"

	"github.com/google/uuid"
)

var errNoBackend = errors.New("the workspace of this task is not open")

// none is a backend that holds nothing and refuses to keep anything.
type none struct{}

// None returns a store that has no tasks and takes none. It answers for a task
// that no open workspace knows, in the words of a store that does not know it.
func None() *Store {
	s, _ := NewStore(none{}) // nothing is read, so nothing fails
	return s
}

func (none) Init(uuid.UUID) error                             { return errNoBackend }
func (none) LoadAll() ([]*Task, []string, error)              { return nil, nil, nil }
func (none) SaveTask(*Task) error                             { return errNoBackend }
func (none) RemoveTask(uuid.UUID) error                       { return nil }
func (none) SaveEvent(uuid.UUID, int, TaskEvent) error        { return errNoBackend }
func (none) LoadEvents(uuid.UUID) ([]TaskEvent, int64, error) { return nil, 0, nil }
func (none) CompactEvents(uuid.UUID, []TaskEvent) error       { return errNoBackend }
func (none) SaveBlob(uuid.UUID, string, []byte) error         { return errNoBackend }
func (none) ReadBlob(uuid.UUID, string) ([]byte, error)       { return nil, fs.ErrNotExist }
func (none) DeleteBlob(uuid.UUID, string) error               { return nil }
func (none) ListBlobs(uuid.UUID, string) ([]string, error)    { return nil, nil }
func (none) ListBlobOwners(string) ([]uuid.UUID, error)       { return nil, nil }
