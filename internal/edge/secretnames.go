// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/production"
)

// The secrets of the server, by the name of their [envconfig.Secret].
const (
	githubSecret    = "github"
	linearSecret    = "linear"
	googleAppSecret = "calendar-google-app"
	speechSecret    = "speech-service"
)

// SecretNames returns the names of all secrets that the server with these folders can
// have. The keyring of the system has no list of them.
func SecretNames(configDir, dataDir string) ([]string, error) {
	names := []string{githubSecret, linearSecret, googleAppSecret, speechSecret, client.TokenName}
	accounts, err := calendar.NewAccounts(filepath.Join(configDir, "calendars"), nil, nil).SecretNames()
	if err != nil {
		return nil, err
	}
	sources, err := production.SecretNames(dataDir)
	return append(append(names, accounts...), sources...), err
}
