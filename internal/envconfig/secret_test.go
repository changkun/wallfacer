// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/homefolder"
)

// kept returns a secret beside settings that keep secrets in mode, and a
// function that changes the mode as the settings page does.
func kept(t *testing.T, mode string) (Secret, func(mode string)) {
	t.Helper()
	keyring.MockInit()
	env := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(env, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	set := func(mode string) {
		t.Helper()
		if err := Update(env, Updates{SecretStore: &mode}); err != nil {
			t.Fatal(err)
		}
	}
	set(mode)
	return Secret{EnvFile: env, Name: "github"}, set
}

// written returns the content of every file in the folder of the settings.
func written(t *testing.T, s Secret) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(filepath.Dir(s.EnvFile), "*"))
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range append(files, s.EnvFile) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	return all.String()
}

func expect(t *testing.T, s Secret, want string) {
	t.Helper()
	if got, err := s.Load(); err != nil || got != want {
		t.Errorf("Load() = %q, %v; want %q", got, err, want)
	}
}

func TestSecretIsKeptWhereTheSettingsSay(t *testing.T) {
	for _, mode := range []string{"file", "keyring"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := kept(t, mode)
			expect(t, s, "")
			for _, value := range []string{"first", "second"} {
				if err := s.Save(value); err != nil {
					t.Fatal(err)
				}
				expect(t, s, value)
			}
			if inFile := strings.Contains(written(t, s), "second"); inFile != (mode == "file") {
				t.Errorf("in a file: %v", inFile)
			}
			if err := errors.Join(s.Delete(), s.Delete()); err != nil {
				t.Errorf("Delete: %v", err)
			}
			expect(t, s, "")
		})
	}
}

func TestSecretFollowsTheSettings(t *testing.T) {
	s, set := kept(t, "file")
	if err := s.Save("value"); err != nil {
		t.Fatal(err)
	}
	set("keyring")
	expect(t, s, "value")
	if strings.Contains(written(t, s), "value") {
		t.Error("the file still has it after the person chose the keyring")
	}
	set("file")
	expect(t, s, "value")
}

func TestSecretIsForItsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permissions")
	}
	s, _ := kept(t, "file")
	if err := s.Save("value"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(s.EnvFile), "github.secret"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %v", info.Mode())
	}
}

func TestALockedKeyringIsAnErrorOnlyForItsUsers(t *testing.T) {
	s, _ := kept(t, "file")
	keyring.MockInitWithError(errors.New("locked"))
	expect(t, s, "")
	if err := s.Save("value"); err != nil {
		t.Errorf("Save with files: %v", err)
	}
	expect(t, s, "value")

	s, _ = kept(t, "keyring")
	keyring.MockInitWithError(errors.New("locked"))
	if _, err := s.Load(); !errors.Is(err, ErrSecretStore) {
		t.Errorf("Load from a locked keyring: %v", err)
	}
	if err := s.Save("value"); !errors.Is(err, ErrSecretStore) {
		t.Errorf("Save to a locked keyring: %v", err)
	}
}

// The entry in the keyring is named after the folder, which can move.
func TestSecretIsFoundAfterItsFolderHasMoved(t *testing.T) {
	keyring.MockInit()
	home, mode := t.TempDir(), "keyring"
	was := filepath.Join(home, ".wallfacer")
	if err := os.Mkdir(was, 0o755); err != nil {
		t.Fatal(err)
	}
	before := Secret{EnvFile: filepath.Join(was, ".env"), Name: "github"}
	if err := errors.Join(os.WriteFile(before.EnvFile, nil, 0o600), Update(before.EnvFile, Updates{SecretStore: &mode}), before.Save("token")); err != nil {
		t.Fatal(err)
	}
	now := homefolder.Settle(home, homefolder.Move{IsServed: func(string) bool { return false }, Before: func(string) {}})
	if now == was {
		t.Skip("this system makes no links here, so the folder stays")
	}
	after := Secret{EnvFile: filepath.Join(now, ".env"), Name: "github"}
	expect(t, after, "token")
	expect(t, before, "token") // by the path that leads there
	if err := after.Delete(); err != nil {
		t.Fatal(err)
	}
	expect(t, before, "")
}
