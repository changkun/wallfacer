// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/pkg/cmdexec"
)

// The first page proposes the repository that the person was in, whatever folder of it.
func TestServer_SaysWhereItWasStarted(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repository := filepath.Join(dir, "my app")
	inside := filepath.Join(repository, "cmd")
	home := filepath.Join(dir, "home")
	for _, d := range []string{inside, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{repository, home} {
		if err := cmdexec.Git(d, "init", "-q").Run(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	for _, tc := range []struct{ name, in, want string }{
		{"in a repository", inside, repository},
		{"outside of one", dir, ""},
		{"in a home folder that is one", home, ""},
		{"nowhere that is known", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := t.TempDir()
			env := filepath.Join(at, ".env")
			if err := os.WriteFile(env, []byte("WALLFACER_SERVER_API_KEY=key-1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			sc := startServer(t, at, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(at, "data"), EnvFile: env, StartedIn: tc.in}, testFS(t), testFS(t))
			defer sc.Shutdown()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/workspaces", nil)
			req.Header.Set("Authorization", "Bearer key-1")
			w := httptest.NewRecorder()
			sc.Srv.Handler.ServeHTTP(w, req)
			var got struct {
				StartedIn string `json:"started_in"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got, json.MatchCaseInsensitiveNames(false)); err != nil || got.StartedIn != tc.want {
				t.Errorf("started in %q, want %q (%v): %s", got.StartedIn, tc.want, err, w.Body)
			}
		})
	}
}
