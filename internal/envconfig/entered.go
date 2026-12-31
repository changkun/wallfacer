// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"errors"
	"io/fs"
	"maps"
)

// Settings are those of an env file with changes that nobody has saved, such as a key that a
// person has entered to try it. They are only in memory: a file or an entry of the keyring with
// the key would stay when the server is killed.
type Settings struct{ values map[string]string }

// With returns the settings of the env file at path with some changes. A file that is not there,
// as with an empty path, has none.
func With(path string, u Updates) (Settings, error) {
	values := map[string]string{}
	if path != "" {
		saved, err := ReadRaw(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Settings{}, err
		}
		maps.Copy(values, saved)
	}
	for name, value := range u.byName() {
		switch {
		case value == nil:
		case *value == "":
			delete(values, name)
		default:
			values[name] = *value
		}
	}
	return Settings{values}, nil
}

// Config returns the known ones, as [Parse] does for a file.
func (s Settings) Config() Config { return configOf(s.values) }

// Values returns all of them by their names, as [ReadRaw] does for a file.
func (s Settings) Values() map[string]string { return maps.Clone(s.values) }
