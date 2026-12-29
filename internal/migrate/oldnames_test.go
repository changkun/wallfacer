// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/migrate"
)

// The names of the settings change in the file, and what else is in it stays as it is.
func TestSettingsHaveTheNameOfTheProgram(t *testing.T) {
	const was = "# The settings of Wallfacer\n\n" +
		"export WALLFACER_MODEL='opus' # mine\n  # WALLFACER_TEST_MODEL=\n#WALLFACER_REVIEW_FORKS = 2\n" +
		"WALLFACER_MAX_PARALLEL=3\nNEUTRON_MAX_PARALLEL=5\n# WALLFACER_AUTO_PUSH=true\n" +
		"ANTHROPIC_API_KEY=sk-1\nMY_WALLFACER_MODEL=1"
	const want = "# The settings of Wallfacer\n\n" +
		"export NEUTRON_MODEL='opus' # mine\n  # NEUTRON_TEST_MODEL=\n#NEUTRON_REVIEW_FORKS = 2\n" +
		"NEUTRON_MAX_PARALLEL=5\n# WALLFACER_AUTO_PUSH=true\n" +
		"ANTHROPIC_API_KEY=sk-1\nMY_WALLFACER_MODEL=1"
	h := homeWith(t, map[string]string{".env": was}).migrated()
	if is := h.read(".env"); is != want {
		t.Errorf("the settings are\n%s\nwant\n%s", is, want)
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		t.Errorf("due = %v, %v after the names have changed", due, err)
	}
	// Whoever goes back to v0.8.0 adds these to the file.
	kept := h.read(h.before() + "/.env")
	if count := strings.Count(kept, "WALLFACER_"); count != 4 || strings.Contains(kept, "sk-1") {
		t.Errorf("kept from before:\n%s", kept)
	}
}

func TestLinesOfWindowsStayThoseOfWindows(t *testing.T) {
	h := homeWith(t, map[string]string{".env": "WALLFACER_MODEL=opus\r\nMINE=1\r\n"}).migrated()
	if is := h.read(".env"); is != "NEUTRON_MODEL=opus\r\nMINE=1\r\n" {
		t.Errorf("the settings are %q", is)
	}
}

// The tokens for an organization are where the settings say.
func TestOrganizationsKnowWhereSecretsAre(t *testing.T) {
	keyring.MockInit()
	h := homeWith(t, map[string]string{".env": "WALLFACER_SECRET_STORE=file\n"})
	h.must(migrate.Organizations(h.Place))
	if is := h.read(".env"); is != "NEUTRON_SECRET_STORE=file\n" {
		t.Errorf("the settings are %q", is)
	}
	if h.has("format.json") {
		t.Error("the rest is converted as well")
	}
}

// Whoever keeps the keys in the keyring has the reference to them under an old name.
func TestTheKeysAreStillInTheKeyring(t *testing.T) {
	keyring.MockInit()
	h := homeWith(t, map[string]string{".env": "ANTHROPIC_API_KEY=sk-1\nOPENAI_API_KEY=eyJhbGciOiJub25lIn0.eyJleHAiOjF9.c2ln\n"})
	h.must(envconfig.Set(h.EnvFile, map[string]string{"NEUTRON_SECRET_STORE": "keyring"}))
	h.write(map[string]string{".env": strings.ReplaceAll(h.read(".env"), "NEUTRON_", "WALLFACER_")})
	is, err := envconfig.Parse(h.migrated().EnvFile)
	h.must(err)
	if is.SecretStore != "keyring" || is.APIKey != "sk-1" || is.OpenAIAPIKey != "" {
		t.Errorf("the keys are %q and %q in the %s, want the first alone in the keyring", is.APIKey, is.OpenAIAPIKey, is.SecretStore)
	}
	if file := h.read(".env"); strings.Contains(file, "WALLFACER") || strings.Contains(file, "sk-1") {
		t.Errorf("the settings are\n%s", file)
	}
}
