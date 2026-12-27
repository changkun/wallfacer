// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A Membership is a server that this computer has joined, and whom it acts for
// there. The token is kept apart from it.
type Membership struct {
	Server Server `json:"server"`
	joining.Account
}

// TokenName is the [envconfig.Secret] with the token for the server.
const TokenName = "server"

// Kept is where this computer keeps the one server that it has joined: beside
// the settings, for all that run with them.
//
// The token is a secret like the others there. What it belongs to stands in a
// file of its own, so that a running wallfacer can look for a change every other
// second, and opens the keyring of the system only after one.
type Kept struct {
	path  string
	token envconfig.Secret
}

// In returns where a wallfacer whose settings are in envFile keeps its server.
func In(envFile string) Kept {
	return Kept{
		path:  filepath.Join(filepath.Dir(envFile), "server.json"),
		token: envconfig.Secret{EnvFile: envFile, Name: TokenName},
	}
}

// Membership returns the server that this computer has joined, or none.
func (k Kept) Membership() (m Membership, joined bool, err error) {
	text, err := wholefile.Read(k.path)
	if errors.Is(err, os.ErrNotExist) {
		return Membership{}, false, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &m, jsonopt.Read)
	}
	if err != nil {
		return Membership{}, false, fmt.Errorf("read which server this computer has joined: %w", err)
	}
	return m, true, nil
}

// Token returns what this computer shows to the server that it has joined.
func (k Kept) Token() (string, error) {
	token, err := k.token.Load()
	if err != nil {
		return "", fmt.Errorf("read the token of the server: %w", err)
	}
	return token, nil
}

// Save keeps a server in place of the one before. The token comes first: once
// the file has changed, a running wallfacer takes both.
func (k Kept) Save(m Membership, token string) error {
	if err := os.MkdirAll(filepath.Dir(k.path), 0o755); err != nil {
		return fmt.Errorf("keep the server: %w", err)
	}
	if err := k.token.Save(token); err != nil {
		return fmt.Errorf("keep the token of the server: %w", err)
	}
	if err := wholefile.WriteJSON(k.path, m, 0o600); err != nil {
		return fmt.Errorf("keep the server: %w", err)
	}
	return nil
}

// Delete forgets the server. It is no error when there is none.
func (k Kept) Delete() error {
	if err := os.Remove(k.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("forget the server: %w", err)
	}
	if err := k.token.Delete(); err != nil {
		return fmt.Errorf("forget the token of the server: %w", err)
	}
	return nil
}
