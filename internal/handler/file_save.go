// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"sync"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A file that a person edits in the console is answered with its version in the
// ETag header. A save that names this version in If-Match is refused when the
// file has changed since. A save without If-Match replaces whatever is there.

var (
	failFileChanged = newFailure(http.StatusConflict, "file_changed",
		"This file was changed since you opened it. Reload it to see the change, or save again to replace it.")
	failFileNotText = newFailure(http.StatusConflict, "file_not_text",
		"This file is not plain text. Saving it here would damage it, so it was left as it is.")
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

// saveFile replaces the content of a text file and keeps its permissions. It
// returns errFileChanged when startedFrom is a version and not the one on disk.
func saveFile(path string, data []byte, startedFrom string) error {
	saveMu.Lock()
	defer saveMu.Unlock()
	perm := fs.FileMode(0o644)
	info, err := os.Stat(path)
	if err == nil {
		perm = info.Mode().Perm()
	}
	old, err := wholefile.Read(path)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	case bytes.IndexByte(old, 0) >= 0 || !utf8.Valid(old):
		return errFileNotText
	case startedFrom != "" && startedFrom != fileVersion(old):
		return errFileChanged
	}
	return wholefile.Write(path, data, perm)
}
