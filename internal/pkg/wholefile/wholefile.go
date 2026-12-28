// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package wholefile replaces files as a whole, so that nobody reads one that is half written,
// also on Windows, where a file that somebody reads at the moment cannot be replaced, and one
// that is being replaced cannot be read.
package wholefile

import (
	"encoding/json/v2"
	"io/fs"
	"os"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Write writes a file. After a crash of the computer it can be empty, see [WriteSync].
func Write(file string, content []byte, mode fs.FileMode) error {
	return whenFree(file, func() error { return atomicfile.Write(file, content, mode) })
}

// WriteJSON writes v as JSON that a person can read, like [Write].
func WriteJSON(file string, v any, mode fs.FileMode) error {
	return whenFree(file, func() error { return atomicfile.WriteJSON(file, v, mode) })
}

// WriteSync writes a file that is there after a crash of the computer as well. It takes longer.
func WriteSync(file string, content []byte, mode fs.FileMode) error {
	return whenFree(file, func() error { return atomicfile.WriteSync(file, content, mode) })
}

// WriteJSONSync writes the same as [WriteJSON], like [WriteSync].
func WriteJSONSync(file string, v any, mode fs.FileMode) error {
	content, err := json.Marshal(v, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return err
	}
	return WriteSync(file, content, mode)
}

// Read returns what is in a file that somebody replaces with this package.
func Read(file string) ([]byte, error) {
	return WhenFree(nil, func() ([]byte, error) {
		defer toRead(file)()
		return os.ReadFile(file)
	})
}

func whenFree(file string, write func() error) error {
	_, err := WhenFree(nil, func() (struct{}, error) {
		defer toWrite(file)()
		return struct{}{}, write()
	})
	return err
}
