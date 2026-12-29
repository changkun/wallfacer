// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/product"
)

const secretService = "wallfacer"
const secretModeKey = "NEUTRON_SECRET_STORE"
const secretBundleKey = "NEUTRON_SECRET_BUNDLE"

// ErrSecretStore marks a configuration error that must prevent agent launch.
// Keyring errors are deliberately not wrapped: platform errors can include
// command input, which may contain credentials.
var ErrSecretStore = errors.New("provider secret storage unavailable")

var envMu sync.RWMutex
var writeEnvFile = wholefile.Write

var providerSecretKeys = []string{
	"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN",
	"OPENAI_API_KEY", "CURSOR_API_KEY", "OPENCODE_SERVER_PASSWORD",
}

// ownSecrets are the settings that open the server itself: its API, and the sign-in at it.
var ownSecrets = []string{"NEUTRON_SERVER_API_KEY", "AUTH_CLIENT_SECRET", "AUTH_COOKIE_KEY"}

// IsOwnSecret reports whether the variable with this name has a secret of the server
// itself. An agent never gets one: it would be in the transcript of an agent that prints
// its environment. Other names that begin like these can belong to the person's project.
func IsOwnSecret(name string) bool { return slices.Contains(ownSecrets, name) }

type secretBundle struct {
	Version int               `json:"version"`
	Values  map[string]string `json:"values"`
}

// rawValues returns the values in a file by their present names. A file that was not converted
// yet, or into which somebody has copied a line from an older text, has old ones: a value that
// counted under no name would be missed, and a secret among them would reach every agent.
func rawValues(raw []byte) map[string]string {
	values := dotenv.Parse(raw)
	for name, value := range values {
		if now := product.Variable(name); now != name {
			delete(values, name)
			if _, set := values[now]; !set {
				values[now] = value
			}
		}
	}
	return values
}

func storageMode(values map[string]string) (string, error) {
	mode := values[secretModeKey]
	if mode == "" {
		mode = "file"
	}
	if mode != "file" && mode != "keyring" {
		return "", fmt.Errorf("%w: choose file or keyring", ErrSecretStore)
	}
	return mode, nil
}

func resolveSecrets(values map[string]string) error {
	mode, err := storageMode(values)
	if err != nil {
		return err
	}
	if mode == "file" {
		return nil
	}
	ref := values[secretBundleKey]
	if _, err := uuid.Parse(ref); err != nil {
		return fmt.Errorf("%w: invalid credential reference", ErrSecretStore)
	}
	encoded, err := keyring.Get(secretService, ref)
	if err != nil {
		return fmt.Errorf("%w: unlock the system keyring and restore the credential bundle", ErrSecretStore)
	}
	var bundle secretBundle
	if err := json.Unmarshal([]byte(encoded), &bundle, jsonopt.Read); err != nil || bundle.Version != 1 || bundle.Values == nil {
		return fmt.Errorf("%w: invalid credential bundle", ErrSecretStore)
	}
	for _, k := range providerSecretKeys {
		values[k] = bundle.Values[k]
	}
	return nil
}

// readConfigFile resolves provider credentials without serializing them back
// through env syntax, which would corrupt passwords containing quotes or '#'.
func readConfigFile(path string) ([]byte, map[string]string, error) {
	envMu.RLock()
	defer envMu.RUnlock()
	raw, err := wholefile.Read(path)
	if err != nil {
		return nil, nil, err
	}
	values := rawValues(raw)
	if err := resolveSecrets(values); err != nil {
		return nil, nil, err
	}
	return raw, values, nil
}

// updateSecrets stages and verifies a fresh bundle before atomically publishing
// its reference. Existing credentials remain usable if either write fails.
// The caller holds envMu. clone preserves the source bundle for test sessions.
func updateSecrets(path string, raw []byte, updates map[string]*string, clone bool) error {
	values := rawValues(raw)
	oldMode, err := storageMode(values)
	if err != nil {
		return err
	}
	if err := resolveSecrets(values); err != nil {
		return err
	}
	oldRef := values[secretBundleKey]
	mode := oldMode
	if v := updates[secretModeKey]; v != nil {
		mode = *v
	}
	if mode != "file" && mode != "keyring" {
		return fmt.Errorf("%w: choose file or keyring", ErrSecretStore)
	}
	changed := clone || mode != oldMode
	for _, k := range providerSecretKeys {
		if v := updates[k]; v != nil {
			changed = changed || values[k] != *v
			values[k] = *v
		}
	}
	newRef := oldRef
	if mode == "keyring" {
		if changed {
			bundle := secretBundle{Version: 1, Values: make(map[string]string)}
			for _, k := range providerSecretKeys {
				if values[k] != "" {
					bundle.Values[k] = values[k]
				}
			}
			encoded, err := json.Marshal(bundle, jsonopt.Write)
			if err != nil {
				return fmt.Errorf("%w: encode credentials", ErrSecretStore)
			}
			newRef = uuid.NewString()
			if err := keyring.Set(secretService, newRef, string(encoded)); err != nil {
				_ = keyring.Delete(secretService, newRef)
				return fmt.Errorf("%w: could not save; unlock the system keyring", ErrSecretStore)
			}
			if saved, err := keyring.Get(secretService, newRef); err != nil || saved != string(encoded) {
				_ = keyring.Delete(secretService, newRef)
				return fmt.Errorf("%w: credential verification failed", ErrSecretStore)
			}
		}
		for _, k := range providerSecretKeys {
			empty := ""
			updates[k] = &empty
		}
		updates[secretBundleKey] = &newRef
	} else if oldMode == "keyring" {
		for _, k := range providerSecretKeys {
			v := values[k]
			updates[k] = &v
		}
		empty := ""
		updates[secretBundleKey] = &empty
	}
	if err := writeEnvFile(path, renderUpdates(raw, updates), 0600); err != nil {
		if newRef != oldRef {
			_ = keyring.Delete(secretService, newRef)
		}
		return fmt.Errorf("write env file: %w", err)
	}
	if !clone && oldMode == "keyring" && (newRef != oldRef || mode != oldMode) {
		// A failed deletion leaves an unreferenced credential, never a broken
		// active configuration. Some keyrings disallow deletion while locked.
		_ = keyring.Delete(secretService, oldRef)
	}
	return nil
}

// CloneForTest copies settings into an existing temporary file, giving keyring
// credentials their own reference so overrides cannot change the saved bundle.
func CloneForTest(source, destination string) error {
	envMu.Lock()
	defer envMu.Unlock()
	raw, err := wholefile.Read(source)
	if err != nil {
		return err
	}
	return updateSecrets(destination, raw, make(map[string]*string), true)
}

// RemoveTestFile removes the temporary file and its independently owned bundle.
// Only pass a file created by CloneForTest or a new standalone temporary file.
func RemoveTestFile(path string) {
	envMu.Lock()
	defer envMu.Unlock()
	if raw, err := wholefile.Read(path); err == nil {
		values := rawValues(raw)
		if values[secretModeKey] == "keyring" {
			_ = keyring.Delete(secretService, values[secretBundleKey])
		}
	}
	_ = os.Remove(path)
}
