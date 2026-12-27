// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"net/url"
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Portable returns the settings of an env file that can be given away: those that this
// package knows and that open no account. A line that it does not know can be a secret
// of the person's own, so it is not among them.
func Portable(path string) ([]byte, error) {
	envMu.RLock()
	defer envMu.RUnlock()
	raw, err := wholefile.Read(path)
	if err != nil {
		return nil, err
	}
	values, updates := rawValues(raw), map[string]*string{}
	for _, key := range knownKeys {
		if value := values[key]; isPortable(key) && !hasPassword(value) {
			updates[key] = &value
		}
	}
	return renderUpdates(nil, updates), nil
}

// WithSecrets returns the whole of an env file, with the keys of the model providers
// in it also when the person keeps them in the keyring of the system.
func WithSecrets(path string) ([]byte, error) {
	raw, values, err := readConfigFile(path)
	if err != nil || values[secretModeKey] != "keyring" {
		return raw, err
	}
	updates := map[string]*string{secretModeKey: new(string), secretBundleKey: new(string)}
	for _, key := range providerSecretKeys {
		updates[key] = new(values[key])
	}
	return renderUpdates(raw, updates), nil
}

// Adopt returns the content of an env file with the settings of [Portable] in place of
// its own. Its secrets, and what this package does not know, stay as they are.
func Adopt(raw, portable []byte) []byte {
	values, updates := rawValues(portable), map[string]*string{}
	for _, key := range knownKeys {
		if isPortable(key) {
			updates[key] = new(values[key])
		}
	}
	return renderUpdates(raw, updates)
}

func isPortable(key string) bool {
	return key != secretModeKey && key != secretBundleKey && key != "WALLFACER_SERVER_API_KEY" && !slices.Contains(providerSecretKeys, key)
}

func hasPassword(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.User != nil
}
