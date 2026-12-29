// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/migrate"
)

// A server of version 0.8 holds no lock. It would write its own form over what a newer one
// has converted.
func TestStart_WhileAnEarlierVersionRuns(t *testing.T) {
	const old = "WALLFACER_PLANNING_WINDOW_DAYS=7\n"
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/config" || r.Header.Get("Authorization") != "Bearer of-this-folder" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer other.Close()
	t.Setenv("WALLFACER_SERVER_API_KEY", "of-a-client") // which a server does not have for its own
	for name, tt := range map[string]struct {
		key, env string
		starts   bool
		newTasks bool // the folder of the tasks is not there yet
	}{
		"with the key of the folder":          {key: "of-this-folder", env: old},
		"with the key of the settings":        {env: old + "WALLFACER_SERVER_API_KEY=of-this-folder\n"},
		"for another folder":                  {key: "of-another-one-that-has-its-own-key", env: old, starts: true},
		"before anything has made a key":      {env: old, starts: true},
		"when there is nothing to be changed": {key: "of-this-folder", starts: true},
		"with a new folder for the tasks":     {key: "of-this-folder", starts: true, newTasks: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			env := filepath.Join(dir, ".env")
			tasks := filepath.Join(dir, "data")
			for path, content := range map[string]string{env: tt.env, filepath.Join(dir, serverAPIKeyFile): tt.key} {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tt.env == "" { // it has the present form
				if err := errors.Join(os.Mkdir(tasks, 0o755), migrate.Run(backup.Place{Config: dir, Data: tasks, EnvFile: env})); err != nil {
					t.Fatal(err)
				}
			}
			if tt.newTasks {
				if err := os.RemoveAll(tasks); err != nil {
					t.Fatal(err)
				}
			}
			sc, err := Start(dir, ServerConfig{LogFormat: "text", Addr: other.Listener.Addr().String(), DataDir: tasks, EnvFile: env}, testFS(t), testFS(t))
			if err == nil {
				sc.Shutdown()
			}
			if tt.starts {
				if err != nil {
					t.Errorf("the start fails with %v", err)
				}
				return
			}
			if !errors.Is(err, migrate.ErrInUse) {
				t.Errorf("the start fails with %v, want %v", err, migrate.ErrInUse)
			}
			if is, err := os.ReadFile(env); err != nil || string(is) != tt.env {
				t.Errorf("the settings are %q now, %v", is, err)
			}
		})
	}
}
