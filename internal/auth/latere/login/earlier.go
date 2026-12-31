// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package login

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// takeOver moves the sign-in from the file in which Wallfacer had one of its own, so that whoever
// was signed in stays so. One that this computer has already wins. A file that is not of the
// service is of another program, which has used the same name, and stays.
func (k *Keeper) takeOver(ctx context.Context) error {
	if os.Getenv(fileVar) != "" {
		return nil // whoever names a file wants what is in it, and not what is elsewhere
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil //nolint:nilerr // without such a folder there never was a file in it
	}
	earlier := filepath.Join(dir, "latere", "token.json")
	if _, err := os.Stat(earlier); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	lock, err := k.alone(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	content, err := wholefile.Read(earlier)
	if errors.Is(err, fs.ErrNotExist) { // another Wallfacer was first
		return nil
	}
	var was struct {
		AccessToken  string    `json:"access_token"`
		RefreshToken string    `json:"refresh_token"`
		Expiry       time.Time `json:"expiry"`
	}
	if err == nil {
		err = json.Unmarshal(content, &was, jsonopt.Read)
	}
	if err != nil {
		return fmt.Errorf("read the sign-in that an earlier version has saved: %w", err)
	}
	s := saved{AccessToken: was.AccessToken, RefreshToken: was.RefreshToken, TokenType: "Bearer", ExpiresAt: was.Expiry}
	of := s.says()
	if !k.isOurs(of.Issuer) {
		return nil
	}
	s.ClientID = cmp.Or(of.ClientID, k.config.ClientID)
	if _, err := k.read(); errors.Is(err, ErrNone) && (s.RefreshToken != "" || s.holds(0)) {
		if err := k.write(s); err != nil {
			return err
		}
	}
	if err := wholefile.Remove(earlier); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete the sign-in that an earlier version has saved: %w", err)
	}
	return nil
}
