// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A Secret is one credential that wallfacer itself uses and no agent gets, such
// as the connection to GitHub. It is kept where the person keeps the keys of the
// model providers: in the keyring of the system, or in a file beside the
// settings that only they can read.
//
// It is not one of the settings. Those are given to agents, and are written
// again as a whole each time one of them changes.
type Secret struct {
	EnvFile string // the file of the settings, which say where secrets are kept
	Name    string // the name of the file without its ending, unique per secret
}

// place is one of the two places. The secret can be in the other one when the
// person changed their mind since it was saved.
type place interface {
	load() (string, error) // "" when it is not there
	save(value string) error
	remove() error
}

func (s Secret) places() (now, other place, err error) {
	dir, name := filepath.Dir(s.EnvFile), s.Name+".secret"
	file, ring := secretFile(filepath.Join(dir, name)), secretRing(filepath.Join(homefolder.Known(dir), name))
	cfg, err := Parse(s.EnvFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("find where %s is kept: %w", s.Name, err)
	}
	if cfg.SecretStore == "keyring" {
		return ring, file, nil
	}
	return file, ring, nil
}

// Load returns the value, or "" when there is none.
func (s Secret) Load() (string, error) {
	now, other, err := s.places()
	if err != nil {
		return "", err
	}
	value, err := now.load()
	if value != "" || err != nil {
		return value, err
	}
	value, err = other.load()
	if err != nil {
		// A keyring that cannot be opened is no reason to fail when the person does
		// not use it.
		slog.Debug("a secret is only looked for in one place", "secret", s.Name, "error", err)
	}
	if value == "" {
		return "", nil
	}
	return value, s.Save(value)
}

// Save keeps value in place of the one before.
func (s Secret) Save(value string) error {
	now, other, err := s.places()
	if err != nil {
		return err
	}
	if err := now.save(value); err != nil {
		return err
	}
	// What stays there is out of date and is not read as long as this one exists.
	_ = other.remove()
	return nil
}

// Delete forgets the value. It is no error when there is none.
func (s Secret) Delete() error {
	now, other, err := s.places()
	if err != nil {
		return err
	}
	// Without a keyring there is nothing in it either.
	_ = other.remove()
	return now.remove()
}

type secretFile string

func (f secretFile) load() (string, error) {
	value, err := wholefile.Read(string(f))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(value), err
}

func (f secretFile) save(value string) error {
	return wholefile.WriteSync(string(f), []byte(value), 0o600)
}

func (f secretFile) remove() error {
	if err := os.Remove(string(f)); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// secretRing is the name of an entry in the keyring. It holds the path that the folder of the
// settings had first, so two installations on one computer have an entry each, and one that has
// moved finds its own.
type secretRing string

func (r secretRing) load() (string, error) {
	value, err := keyring.Get(secretService, string(r))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("%w: unlock the system keyring", ErrSecretStore)
	}
	return value, nil
}

func (r secretRing) save(value string) error {
	if err := keyring.Set(secretService, string(r), value); err != nil {
		return fmt.Errorf("%w: could not save; unlock the system keyring", ErrSecretStore)
	}
	return nil
}

func (r secretRing) remove() error {
	if err := keyring.Delete(secretService, string(r)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("%w: could not delete; unlock the system keyring", ErrSecretStore)
	}
	return nil
}
