// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"sync"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/failure"
)

// A file that a person edits in the console is answered with its version in the
// ETag header. A save that names this version in If-Match is refused when the
// file has changed since. A save without If-Match replaces whatever is there.

var (
	failFileChanged = failure.New(failure.Conflict, "file_changed",
		"This file has changed since you opened it. Reload it, or save again to overwrite it.")
	failFileNotText = failure.New(failure.Conflict, "file_not_text",
		"This file is not plain text and cannot be saved here.")
)

var (
	errFileChanged = errors.New("the file is not the version that was read")
	errFileNotText = errors.New("the file is not text")
)

// fileVersion identifies the content of a file, in the form of an ETag. A file
// that does not exist has the version of an empty one.
func fileVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// saveMu makes the check of a version and the write that follows one step.
var saveMu sync.Mutex

// saveIn writes a text in the place of the one that read returns, which need not exist. It returns
// errFileChanged when startedFrom is a version and not the one of that text.
func saveIn(startedFrom string, read func() ([]byte, error), write func() error) error {
	saveMu.Lock()
	defer saveMu.Unlock()
	old, err := read()
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	case bytes.IndexByte(old, 0) >= 0 || !utf8.Valid(old):
		return errFileNotText
	case startedFrom != "" && startedFrom != fileVersion(old):
		return errFileChanged
	}
	return write()
}
