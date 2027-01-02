// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package wholefile replaces files as a whole, so that nobody reads one that is half written,
// also on Windows, where a file that somebody reads at the moment cannot be replaced, and one
// that is being replaced cannot be read.
package wholefile

import (
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Write writes a file. After a crash of the computer it can be empty, see [WriteSync].
func Write(file string, content []byte, mode fs.FileMode) error {
	return whenFree(file, func() error { return atomicfile.Write(file, content, mode) })
}

// WriteIn is [Write] for a file in a root, by its path there. No link leads out of that.
func WriteIn(root *os.Root, file string, content []byte, mode fs.FileMode) error {
	return whenFree(filepath.Join(root.Name(), file), func() error {
		next := filepath.Join(filepath.Dir(file), ".tmp-"+rand.Text())
		err := writeNew(root, next, content, mode)
		if err == nil {
			err = root.Rename(next, file)
		}
		if err != nil {
			_ = root.Remove(next) // the error says what is wrong, and it may not be there
		}
		return err
	})
}

func writeNew(root *os.Root, file string, content []byte, mode fs.FileMode) error {
	f, err := root.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	return errors.Join(err, f.Chmod(mode), f.Close())
}

// WriteJSON writes v as JSON that a person can read, like [Write].
func WriteJSON(file string, v any, mode fs.FileMode) error {
	return writeJSON(Write, file, v, mode)
}

// WriteSync writes a file that is there after a crash of the computer as well. It takes longer.
func WriteSync(file string, content []byte, mode fs.FileMode) error {
	return whenFree(file, func() error { return atomicfile.WriteSync(file, content, mode) })
}

// WriteJSONSync writes the same as [WriteJSON], like [WriteSync].
func WriteJSONSync(file string, v any, mode fs.FileMode) error {
	return writeJSON(WriteSync, file, v, mode)
}

func writeJSON(write func(string, []byte, fs.FileMode) error, file string, v any, mode fs.FileMode) error {
	content, err := json.Marshal(v, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return err
	}
	return write(file, content, mode)
}

// Read returns what is in a file that somebody replaces with this package.
func Read(file string) ([]byte, error) {
	return WhenFree(nil, func() ([]byte, error) {
		defer toRead(file)()
		return os.ReadFile(file)
	})
}

// Rename moves a file, also over another one, or a folder. Windows moves neither while somebody
// has it open, or a file in it: a git that ends, or a virus scanner that looks at what is new.
// Who has another way when it cannot be moved uses [os.Rename], which does not wait.
func Rename(from, to string) error {
	return whenFree(to, func() error { return os.Rename(from, to) })
}

// RenameIn is [Rename] within a root.
func RenameIn(root *os.Root, from, to string) error {
	return whenFree(filepath.Join(root.Name(), to), func() error { return root.Rename(from, to) })
}

// Remove deletes a file that others read. Windows deletes none that somebody has open.
func Remove(file string) error {
	return whenFree(file, func() error { return os.Remove(file) })
}

func whenFree(file string, write func() error) error {
	_, err := WhenFree(nil, func() (struct{}, error) {
		defer toWrite(file)()
		return struct{}{}, write()
	})
	return err
}
