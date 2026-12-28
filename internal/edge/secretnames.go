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
	slackSecret     = "slack"
	googleAppSecret = "calendar-google-app"
	speechSecret    = "speech-service"
)

// SecretNames returns the names of all secrets that the server with these settings and
// folders can have. The keyring of the system has no list of them.
func SecretNames(envFile, configDir, dataDir string) ([]string, error) {
	names := []string{githubSecret, linearSecret, slackSecret, googleAppSecret, speechSecret}
	joined, err := client.In(envFile).Memberships()
	if err != nil {
		return nil, err
	}
	for _, m := range joined {
		names = append(names, m.Secret)
	}
	accounts, err := calendar.NewAccounts(filepath.Join(configDir, "calendars"), nil, nil).SecretNames()
	if err != nil {
		return nil, err
	}
	sources, err := production.SecretNames(dataDir)
	return append(append(names, accounts...), sources...), err
}
