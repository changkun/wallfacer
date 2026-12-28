// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"archive/zip"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/joining/client"
)

// A person saves what they have while Wallfacer runs, loses it, and gets it back with
// the server stopped. The key that is on the computer still opens the server.
func TestCommand_BackupAndRestore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot send itself the signal that stops the server")
	}
	parent, folder := t.TempDir(), t.TempDir()
	config := filepath.Join(parent, "config")
	if err := os.Mkdir(config, 0o755); err != nil {
		t.Fatal(err)
	}
	here := []string{"DATA_DIR=", "ENV_FILE="}
	t.Run("while the server runs", func(t *testing.T) {
		s := startRun(t, config, edgetest.Docs(), "WALLFACER_MAX_PARALLEL=7")
		if resp, body := s.do(t, http.MethodPost, "/api/workspaces", `{"name":"parser","folders":["`+filepath.ToSlash(folder)+`"]}`); resp.StatusCode >= 300 {
			t.Fatalf("make a workspace: %d %s", resp.StatusCode, body)
		}
		if code, out := runCommand(t, parent, here, "backup", "saved.zip"); code != 0 || !strings.Contains(out, "saved.zip") || !strings.Contains(out, "--with-secrets adds them") {
			t.Fatalf("backup: %d %s", code, out)
		}
		before, err := os.ReadFile(filepath.Join(config, "workspaces.json"))
		if err != nil {
			t.Fatal(err)
		}
		if code, out := runCommand(t, parent, here, "restore", "saved.zip"); code != 1 || !strings.Contains(out, "Stop it, then restore again") || !strings.Contains(out, "Nothing was changed.") {
			t.Errorf("restore under a server: %d %s", code, out)
		}
		if after, err := os.ReadFile(filepath.Join(config, "workspaces.json")); err != nil || string(after) != string(before) {
			t.Errorf("the workspaces have changed: %s, %v", after, err)
		}
	})
	if err := os.WriteFile(filepath.Join(config, "workspaces.json"), []byte("[]"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := runCommand(t, parent, here, "restore", "saved.zip")
	aside := regexp.MustCompile(`What was there before is in (.*before-restore-[0-9-]+)\.`).FindStringSubmatch(out)
	if code != 0 || aside == nil || !strings.Contains(out, "Those of this computer stay as they were") {
		t.Fatalf("restore: %d %s", code, out)
	}
	if lost, err := os.ReadFile(filepath.Join(aside[1], "workspaces.json")); err != nil || string(lost) != "[]" {
		t.Errorf("what was there before is %q, %v", lost, err)
	}
	cfg, err := envconfig.Parse(filepath.Join(config, ".env"))
	if err != nil || cfg.ServerAPIKey != "key-1" || cfg.MaxParallelTasks != 7 {
		t.Errorf("the settings are %+v, %v", cfg, err)
	}
	t.Run("the server after it", func(t *testing.T) {
		s := startRun(t, config, edgetest.Docs())
		if _, body := s.do(t, http.MethodGet, "/api/workspaces", ""); !strings.Contains(body, `"parser"`) {
			t.Errorf("the workspaces are %s", body)
		}
	})
}

// A server of version 0.8 holds no lock on its folder, so it is asked.
func TestCommand_BackupWhileAnEarlierVersionRuns(t *testing.T) {
	parent := t.TempDir()
	config := filepath.Join(parent, "config")
	if err := os.Mkdir(config, 0o755); err != nil {
		t.Fatal(err)
	}
	const settings = "WALLFACER_SERVER_API_KEY=key-1\nWALLFACER_PLANNING_WINDOW_DAYS=7\n"
	if err := os.WriteFile(filepath.Join(config, ".env"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := runCommand(t, parent, nil, "backup", "saved.zip"); code != 0 {
		t.Fatalf("backup: %d %s", code, out)
	}
	if err := os.WriteFile(filepath.Join(config, ".env"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	earlier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key-1" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer earlier.Close()
	at := []string{"ADDR=" + earlier.Listener.Addr().String()}
	for command, want := range map[string]string{"backup": "stop it, then try again\n", "restore": "Stop it, then restore again", "run": "with a folder of its own, with -home"} {
		if code, out := runCommand(t, parent, at, command, "saved.zip"); code != 1 || !strings.Contains(out, want) {
			t.Errorf("%s: %d %s", command, code, out)
		}
	}
	if is, err := os.ReadFile(filepath.Join(config, ".env")); err != nil || string(is) != settings {
		t.Errorf("the settings are %q, %v", is, err)
	}
}

func TestCommand_RestoreOfANewerVersion(t *testing.T) {
	dir := t.TempDir()
	out, err := os.Create(filepath.Join(dir, "newer.zip"))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	about, err := w.Create("wallfacer-backup.json")
	if err == nil {
		_, err = about.Write([]byte(`{"format":1000,"version":"9.0"}`))
	}
	for _, err := range []error{err, w.Close(), out.Close()} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if code, out := runCommand(t, dir, nil, "restore", "newer.zip"); code != 1 || !strings.Contains(out, "it is of version 9.0. Update this one, then restore again") {
		t.Errorf("%d %s", code, out)
	}
}

// Who keeps their keys in the keyring of the system has them in a backup too, when they
// ask for that.
func TestCommand_BackupWithTheSecretsOfTheKeyring(t *testing.T) {
	for _, name := range []string{"DATA_DIR", "ENV_FILE"} {
		t.Setenv(name, "")
	}
	config, to := t.TempDir(), t.TempDir()
	env := filepath.Join(config, ".env")
	for file, content := range map[string]string{
		env: "WALLFACER_SECRET_STORE=file\n",
		filepath.Join(config, "calendars", "accounts.json"):     `[{"id":"a1","kind":"address","name":"Work"}]`,
		filepath.Join(config, "data", "one", "production.json"): `{"sources":[{"id":"s1","kind":"sentry"},{"id":"s2","kind":"address"}]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ring := "keyring"
	if err := envconfig.Update(env, envconfig.Updates{SecretStore: &ring}); err != nil {
		t.Fatal(err)
	}
	var servers []string
	for _, organization := range []string{"o-1", "o-2"} {
		m, err := client.In(env).Save(t.Context(), client.Membership{Server: "https://team.example.com", OrganizationID: organization}, "token")
		if err != nil {
			t.Fatal(err)
		}
		servers = append(servers, m.Secret+".secret")
	}
	for _, name := range []string{"github", "linear", "speech-service", "calendar-google-app", "calendar-a1", "production-s1"} {
		if err := (envconfig.Secret{EnvFile: env, Name: name}).Save("of " + name); err != nil {
			t.Fatal(err)
		}
	}

	RunBackup(config, []string{"-with-secrets", to})
	files, err := filepath.Glob(filepath.Join(to, "wallfacer-*.zip"))
	if err != nil || len(files) != 1 {
		t.Fatalf("there are %v, %v", files, err)
	}
	archive, err := zip.OpenReader(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	var names []string
	for _, f := range archive.File {
		if strings.HasSuffix(f.Name, ".secret") {
			names = append(names, f.Name)
		}
	}
	slices.Sort(names)
	slices.Sort(servers)
	if want := []string{"calendar-a1.secret", "calendar-google-app.secret", "github.secret", "linear.secret", "production-s1.secret", servers[0], servers[1], "speech-service.secret"}; !slices.Equal(names, want) {
		t.Errorf("the backup has %v, want %v", names, want)
	}
	if token, err := fs.ReadFile(archive, servers[0]); err != nil || string(token) != "token" {
		t.Errorf("the token of the server is %q, %v", token, err)
	}
}
