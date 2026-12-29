// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
)

func TestASettingWithItsOldName(t *testing.T) {
	const both = "WALLFACER_MODEL=old\nNEUTRON_MODEL=new\nWALLFACER_MODEL=older\n"
	for name, c := range map[string]struct {
		file, model string
		update      *string
		after       string
	}{
		"counts":                           {file: "export WALLFACER_MODEL=opus\n", model: "opus", after: "export WALLFACER_MODEL=opus\n"},
		"counts less than the present":     {file: both, model: "new", after: both},
		"gets the present one by a choice": {file: "# mine\nWALLFACER_MODEL=opus\nMINE=1\n", model: "opus", update: new("sonnet"), after: "# mine\nNEUTRON_MODEL=sonnet\nMINE=1\n"},
		"goes when nothing is chosen":      {file: both + "MINE=1\n", model: "new", update: new(""), after: "MINE=1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeEnvFile(t, c.file)
			is, err := envconfig.Parse(path)
			if err != nil || is.Model != c.model {
				t.Errorf("the model is %q, %v, want %q", is.Model, err, c.model)
			}
			if err := envconfig.Update(path, envconfig.Updates{Model: c.update}); err != nil {
				t.Fatal(err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != c.after {
				t.Errorf("the file is\n%s%v, want\n%s", after, err, c.after)
			}
		})
	}
}

// What keeps a secret of the server from an agent goes by the name that is read here.
func TestASecretWithItsOldName(t *testing.T) {
	values, err := envconfig.ReadRaw(writeEnvFile(t, "WALLFACER_SERVER_API_KEY=ours\n"))
	if err != nil || len(values) != 1 || values["NEUTRON_SERVER_API_KEY"] != "ours" || !envconfig.IsOwnSecret("NEUTRON_SERVER_API_KEY") {
		t.Errorf("read as %q, %v", values, err)
	}
}

// The entry in the keyring has the path of the folder as its name, and nobody can rename it.
func TestASecretInTheKeyringStaysWhenTheFolderMoves(t *testing.T) {
	keyring.MockInit()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	old, now := filepath.Join(home, ".wallfacer"), filepath.Join(home, ".neutron")
	in := func(folder string) envconfig.Secret {
		return envconfig.Secret{EnvFile: filepath.Join(folder, ".env"), Name: "github"}
	}
	mode := "keyring"
	err := os.Mkdir(old, 0o700)
	err = errors.Join(err, os.WriteFile(in(old).EnvFile, nil, 0o600), envconfig.Update(in(old).EnvFile, envconfig.Updates{SecretStore: &mode}))
	if err := errors.Join(err, in(old).Save("token"), os.Rename(old, now)); err != nil {
		t.Fatal(err)
	}
	if value, err := in(now).Load(); err != nil || value != "token" {
		t.Errorf("after the move the secret is %q, %v", value, err)
	}
}
