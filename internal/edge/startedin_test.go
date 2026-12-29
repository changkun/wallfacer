// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The first page proposes the repository that the person was in, whatever folder of it.
func TestServer_SaysWhereItWasStarted(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repository := filepath.Join(dir, "my app")
	inside := filepath.Join(repository, "cmd")
	empty := filepath.Join(dir, "empty")
	home := filepath.Join(dir, "home")
	for _, d := range []string{inside, empty, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{repository, empty, home} {
		if err := cmdexec.Git(d, "init", "-q", "-b", "topic").Run(); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{filepath.Join(inside, "main.go"), filepath.Join(empty, "README.md")} {
		if err := os.WriteFile(file, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	type place struct {
		Folder string `json:"folder"`
		Branch string `json:"branch"`
		Code   bool   `json:"code"`
	}
	for _, tc := range []struct {
		name, in string
		want     *place
	}{
		{"in a repository", inside, &place{Folder: repository, Branch: "topic", Code: true}},
		{"in one without code", empty, &place{Folder: empty, Branch: "topic"}},
		{"outside of one", dir, nil},
		{"in a home folder that is one", home, nil},
		{"nowhere that is known", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			at := t.TempDir()
			env := filepath.Join(at, ".env")
			if err := os.WriteFile(env, []byte("WALLFACER_SERVER_API_KEY=key-1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			sc := startServer(t, at, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(at, "data"), EnvFile: env, StartedIn: tc.in}, testFS(t), testFS(t))
			defer sc.Shutdown()
			ask := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer key-1")
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				sc.Srv.Handler.ServeHTTP(w, req)
				return w
			}
			started := func() *place {
				w := ask(http.MethodGet, "/api/workspaces", "")
				var got struct {
					StartedIn *place `json:"started_in"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &got, json.MatchCaseInsensitiveNames(false)); err != nil {
					t.Fatalf("%v: %s", err, w.Body)
				}
				return got.StartedIn
			}
			if got := started(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("started in %+v, want %+v", got, tc.want)
			}
			if tc.want == nil {
				return
			}
			// It is proposed until it has a workspace.
			body, err := json.Marshal(map[string]any{"folders": []string{tc.want.Folder}}, jsonopt.Write)
			if err != nil {
				t.Fatal(err)
			}
			if w := ask(http.MethodPost, "/api/workspaces", string(body)); w.Code != http.StatusCreated {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}
			if got := started(); got != nil {
				t.Errorf("proposed again: %+v", got)
			}
		})
	}
}
