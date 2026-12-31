// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func secretFixture(t *testing.T) string {
	t.Helper()
	keyring.MockInit()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("ANTHROPIC_API_KEY=original-secret\nWALLFACER_AGENT_NICE=7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestKeyringUpdatesAndExplicitFileMigration(t *testing.T) {
	path := secretFixture(t)
	mode, token := "keyring", "new-secret"
	if err := Update(path, Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	oldRef := rawValues(before)[secretBundleKey]
	if err := Update(path, Updates{APIKey: &token}); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(secretService, oldRef); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("superseded bundle retained")
	}
	if err := Update(path, Updates{Model: new("opus")}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(path)
	if err != nil || cfg.APIKey != token || cfg.AgentNice != 7 {
		t.Fatalf("update lost settings: %v", err)
	}
	mode = "file"
	if err := Update(path, Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "ANTHROPIC_API_KEY="+token) || strings.Contains(string(raw), secretBundleKey) {
		t.Fatal("explicit file migration failed")
	}
	// Windows permissions are ACL-based; FileMode only exposes the read-only
	// attribute there. The migration assertions above still run on Windows.
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatal("credential file must be private")
	}
}

func TestKeyringFailuresPreserveOriginalConfiguration(t *testing.T) {
	for _, failure := range []string{"keyring-write", "file-write", "locked", "malformed", "invalid-reference", "invalid-mode"} {
		t.Run(failure, func(t *testing.T) {
			path := secretFixture(t)
			mode, token := "keyring", "replacement-secret"
			if failure == "locked" || failure == "malformed" || failure == "invalid-reference" {
				if err := Update(path, Updates{SecretStore: &mode}); err != nil {
					t.Fatal(err)
				}
				raw, _ := os.ReadFile(path)
				ref := rawValues(raw)[secretBundleKey]
				switch failure {
				case "locked":
					keyring.MockInitWithError(errors.New("locked replacement-secret"))
				case "malformed":
					_ = keyring.Set(secretService, ref, `{"version":2}`)
				case "invalid-reference":
					_ = os.WriteFile(path, []byte("WALLFACER_SECRET_STORE=keyring\nWALLFACER_SECRET_BUNDLE=invalid\n"), 0600)
				}
				if _, err := Parse(path); !errors.Is(err, ErrSecretStore) {
					t.Fatalf("expected explicit read failure: %v", err)
				}
				if _, err := ReadRaw(path); !errors.Is(err, ErrSecretStore) {
					t.Fatalf("raw reader hid failure: %v", err)
				}
			}
			if failure == "keyring-write" {
				keyring.MockInitWithError(errors.New("keyring error replacement-secret"))
			}
			if failure == "file-write" {
				originalWrite := writeEnvFile
				writeEnvFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
				t.Cleanup(func() { writeEnvFile = originalWrite })
			}
			if failure == "invalid-mode" {
				mode = "invalid"
			}
			before, _ := os.ReadFile(path)
			err := Update(path, Updates{SecretStore: &mode, APIKey: &token})
			if err == nil {
				t.Fatal("expected update failure")
			}
			if strings.Contains(err.Error(), token) {
				t.Fatal("error disclosed a credential")
			}
			after, _ := os.ReadFile(path)
			if string(after) != string(before) {
				t.Fatal("failed update modified original file")
			}
		})
	}
}

// What is only tried changes nothing that is saved, in the file and in the keyring.
func TestWith_ChangesNothingThatIsSaved(t *testing.T) {
	path := secretFixture(t)
	mode := "keyring"
	if err := Update(path, Updates{SecretStore: &mode, OpenAIAPIKey: new("saved-openai"), BaseURL: new("https://saved.example")}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	tried, err := With(path, Updates{APIKey: new("a \"quoted\" # secret"), BaseURL: new("")})
	if err != nil {
		t.Fatal(err)
	}
	if c := tried.Config(); c.APIKey != "a \"quoted\" # secret" || c.OpenAIAPIKey != "saved-openai" || c.BaseURL != "" || c.AgentNice != 7 {
		t.Errorf("the settings that are tried are %+v", c)
	}
	if v := tried.Values(); v["ANTHROPIC_API_KEY"] != "a \"quoted\" # secret" || v["OPENAI_API_KEY"] != "saved-openai" {
		t.Errorf("their values are %v", v)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Errorf("the file is now %s, %v", after, err)
	}
	if saved, err := Parse(path); err != nil || saved.APIKey != "original-secret" {
		t.Errorf("the saved key is now %q, %v", saved.APIKey, err)
	}
}

func TestWith_NoFile(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "none")} {
		tried, err := With(path, Updates{XAIAPIKey: new("key")})
		if err != nil || tried.Config().XAIAPIKey != "key" || len(tried.Values()) != 1 {
			t.Errorf("With(%q) = %v, %v", path, tried.Values(), err)
		}
	}
}

func TestKeyringConcurrentUpdatesPreserveFields(t *testing.T) {
	path := secretFixture(t)
	mode := "keyring"
	if err := Update(path, Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	a, b, c := "claude-new", "openai-new", "xai-new"
	var wg sync.WaitGroup
	for _, u := range []Updates{{APIKey: &a}, {OpenAIAPIKey: &b}, {XAIAPIKey: &c}} {
		wg.Go(func() {
			if err := Update(path, u); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	cfg, err := Parse(path)
	if err != nil || cfg.APIKey != a || cfg.OpenAIAPIKey != b || cfg.XAIAPIKey != c {
		t.Fatalf("concurrent updates lost a field: %v", err)
	}
}

func TestKeyringMigrationRemovesPlaintext(t *testing.T) {
	keyring.MockInit()
	path := filepath.Join(t.TempDir(), ".env")
	original := "# keep this comment\nexport ANTHROPIC_API_KEY='secret-first'\nANTHROPIC_API_KEY=secret-final\nOPENAI_API_KEY=secret-openai\nANTHROPIC_AUTH_TOKEN=secret-gateway\nUNRELATED=keep\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	mode := "keyring"
	if err := updateFile(path, map[string]*string{"WALLFACER_SECRET_STORE": &mode}); err != nil {
		t.Fatal(err)
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(onDisk), "secret-") {
		t.Fatal("provider credentials remain in plaintext after selecting keyring")
	}
	if !strings.Contains(string(onDisk), "# keep this comment") || !strings.Contains(string(onDisk), "UNRELATED=keep") {
		t.Fatal("migration lost unrelated settings")
	}
	cfg, err := Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.APIKey != "secret-final" || cfg.OpenAIAPIKey != "secret-openai" {
		t.Fatal("typed reader did not resolve saved credentials")
	}
	raw, err := ReadRaw(path)
	if err != nil {
		t.Fatal(err)
	}
	if raw["ANTHROPIC_API_KEY"] != cfg.APIKey || raw["ANTHROPIC_AUTH_TOKEN"] != "secret-gateway" {
		t.Fatal("raw and typed readers disagree")
	}
}

func TestCredentialStorageRoundTripPreservesSpecialCharacters(t *testing.T) {
	for _, initialMode := range []string{"file", "keyring"} {
		t.Run(initialMode, func(t *testing.T) {
			path := secretFixture(t)
			mode := initialMode
			token := "  password # 'single' \"double\" \\path\nsecond line\t "
			if err := Update(path, Updates{SecretStore: &mode, APIKey: &token}); err != nil {
				t.Fatal(err)
			}
			for _, mode = range []string{"keyring", "file"} {
				if err := Update(path, Updates{SecretStore: &mode}); err != nil {
					t.Fatal(err)
				}
				cfg, err := Parse(path)
				if err != nil || cfg.APIKey != token {
					t.Fatalf("%s migration changed credential characters: %v", mode, err)
				}
				raw, err := ReadRaw(path)
				if err != nil || raw["ANTHROPIC_API_KEY"] != token {
					t.Fatalf("%s host reader changed credential characters: %v", mode, err)
				}
			}
		})
	}
}
