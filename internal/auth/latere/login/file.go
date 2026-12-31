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
	"strings"
	"time"

	"latere.ai/x/pkg/authkit/jwt"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// fileVar names another file for the sign-in, for the latere command as well.
const fileVar = "LATERE_AUTH_TOKEN_FILE"

// Path returns the file that the sign-in of this computer is in, for a program with some variables.
// The latere command has it there on every system, so it is not in the folder that a system has for
// settings.
func Path(lookup func(name string) string) (string, error) {
	if file := lookup(fileVar); file != "" {
		return file, nil
	}
	dir := lookup("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find the sign-in of this computer: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "latere", "auth-token.json"), nil
}

// latereCommand is the program that a sign-in is of when it names none.
const latereCommand = "latere-cli"

// saved is what the file has. The latere command reads and writes the same fields.
type saved struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	// ClientID is the program that the person signed in with. The service renews and ends the
	// sign-in only for that one, whoever asks.
	ClientID  string    `json:"client_id,omitempty"`
	TokenType string    `json:"token_type,omitempty"`
	ExpiresAt time.Time `json:"expires_at"` // of the access token, or zero when it is not known
	IssuedAt  time.Time `json:"issued_at"`
}

// holds reports whether the access token still opens something after a while.
func (s saved) holds(after time.Duration) bool {
	return s.AccessToken != "" && (s.ExpiresAt.IsZero() || time.Now().Add(after).Before(s.ExpiresAt))
}

// claims are what a token says about itself. Nobody has checked them: they are read from the
// person's own file, and nothing is allowed because of them.
type claims struct {
	Sub      string `json:"sub"`
	Issuer   string `json:"iss"`
	ClientID string `json:"client_id"`
	OrgID    string `json:"org_id"`
}

// says returns the claims, which are empty when the token is no JWT.
func (s saved) says() claims {
	var c claims
	if jwt.DecodePayload(s.AccessToken, &c) != nil {
		return claims{}
	}
	return c
}

// read returns the sign-in of this computer, or why there is none that can be used.
func (k *Keeper) read() (saved, error) {
	content, err := wholefile.Read(k.file)
	if errors.Is(err, fs.ErrNotExist) {
		return saved{}, ErrNone
	}
	if err != nil {
		return saved{}, fmt.Errorf("read the sign-in of this computer: %w", err)
	}
	var s saved
	if err := json.Unmarshal(content, &s, jsonopt.Read); err != nil {
		return saved{}, fmt.Errorf("read the sign-in of this computer in %s: %w", k.file, err)
	}
	if s.AccessToken == "" && s.RefreshToken == "" {
		return saved{}, ErrNone
	}
	if at := s.says().Issuer; at != "" && !k.isOurs(at) {
		return saved{}, fmt.Errorf("%w: %s has one at %s", ErrElsewhere, k.file, at)
	}
	s.ClientID = cmp.Or(s.ClientID, latereCommand)
	return s, nil
}

// isOurs reports whether an issuer is the service that this program uses. What another one has
// given must not be sent to it.
func (k *Keeper) isOurs(issuer string) bool {
	same := func(address string) bool {
		return address != "" && strings.TrimRight(address, "/") == strings.TrimRight(issuer, "/")
	}
	return same(k.config.AuthURL) || same(k.issuer)
}

func (k *Keeper) write(s saved) error {
	if err := wholefile.WriteJSONSync(k.file, s, 0o600); err != nil {
		return fmt.Errorf("save the sign-in of this computer: %w", err)
	}
	return nil
}

// alone waits until no other program changes the file. The caller closes the lock.
func (k *Keeper) alone(ctx context.Context) (*folderlock.Lock, error) {
	if err := os.MkdirAll(filepath.Dir(k.file), 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of the sign-in: %w", err)
	}
	lock, err := folderlock.Wait(ctx, k.file+".lock")
	if errors.Is(err, folderlock.ErrInUse) {
		return nil, fmt.Errorf("another program is changing the sign-in of this computer: %w", err)
	}
	if err != nil {
		logger.Main.WarnContext(ctx, "nothing keeps two programs from renewing the sign-in at Latere at once", "error", err)
	}
	return lock, nil
}
