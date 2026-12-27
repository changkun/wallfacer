// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

func names(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return list
}

func TestBackup_NeedsADatabase(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "saved.zip")
	t.Setenv("WALLFACER_DATABASE_URL", "")
	if _, err := SaveBackup(t.Context(), file, ""); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("a backup of nothing: %v", err)
	}
	if _, err := RestoreBackup(t.Context(), file); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("a restore into nothing: %v", err)
	}
	t.Setenv("WALLFACER_DATABASE_URL", "postgres://u:p@127.0.0.1:1/wallfacer")
	if _, err := SaveBackup(t.Context(), file, ""); err == nil {
		t.Error("a database that is away is saved")
	}
	if left := names(t, dir); len(left) != 0 {
		t.Errorf("a backup that failed leaves %v", left)
	}
	if _, err := RestoreBackup(t.Context(), file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a restore of no file: %v", err)
	}
	if err := os.WriteFile(file, []byte("a letter"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(t.Context(), file); !errors.Is(err, postgres.ErrNoBackup) {
		t.Errorf("a restore of a letter: %v", err)
	}
}

// Somebody who had signed in before the backup still is in the database that it is put
// into.
func TestBackup_KeepsWhoIsSignedIn(t *testing.T) {
	useAnother := func() { t.Setenv("WALLFACER_DATABASE_URL", postgrestest.URL(t)) }
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
	start := func() storage {
		t.Helper()
		kept, err := openStorage(t.Context(), slog.New(slog.DiscardHandler), true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(kept.close)
		return kept
	}
	useAnother()
	session, err := start().people.SignIn(t.Context(), "company", signin.Identity{Issuer: "https://login.example.com", Subject: "1", Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "saved.zip")
	made, err := SaveBackup(t.Context(), file, "v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 || info.Size() != made.Bytes || made.File != file || made.Rows == 0 {
		t.Errorf("made %+v, and there is %v, %v", made, info, err)
	}

	useAnother()
	restored, err := RestoreBackup(t.Context(), file)
	if err != nil || restored.Rows != made.Rows || restored.Version != "v1.2.3" {
		t.Errorf("restored %+v, %v", restored, err)
	}
	if who, err := start().people.Session(t.Context(), session); err != nil || who.Name != "Ada" {
		t.Errorf("the session is that of %+v, %v", who, err)
	}
}

