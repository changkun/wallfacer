// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/joining/client"
)

// The secrets of the server, by the name of their [envconfig.Secret].
const (
	githubSecret    = "github"
	googleAppSecret = "calendar-google-app"
	speechSecret    = "speech-service"
)

// SecretNames returns the names of all secrets that a folder can have. The keyring of
// the system has no list of them.
func SecretNames(configDir string) ([]string, error) {
	accounts, err := calendar.NewAccounts(filepath.Join(configDir, "calendars"), nil, nil).SecretNames()
	return append(accounts, githubSecret, googleAppSecret, speechSecret, client.TokenName), err
}
