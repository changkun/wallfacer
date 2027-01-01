// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// TestStart_NoAddress holds that a start on an address that this machine
// does not have, one reserved for documentation, fails and says why.
func TestStart_NoAddress(t *testing.T) {
	dir := t.TempDir()
	sc, err := Start(dir, ServerConfig{LogFormat: "text", Addr: "192.0.2.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}, testFS(t), testFS(t))
	if err == nil {
		sc.Shutdown()
		t.Fatal("the server listens on an address that is not of this machine")
	}
	if !strings.HasPrefix(err.Error(), "listen: ") {
		t.Errorf("the start fails with %v", err)
	}
}

// TestStart_WithoutAConsole starts what a program needs that has windows of its own: the API
// answers whoever has the key, and there is no page.
func TestStart_WithoutAConsole(t *testing.T) {
	dir := t.TempDir()
	sc := startServer(t, dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}, nil, edgetest.Docs())
	defer sc.Shutdown()
	key, err := os.ReadFile(filepath.Join(dir, "server-api-key"))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{
		"/api/config": http.StatusOK, "/api/workspaces": http.StatusOK, "/api/inbox": http.StatusOK, "/api/devices": http.StatusOK, "/api/backup": http.StatusOK,
		"/": http.StatusNotFound,
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(key)))
		rec := httptest.NewRecorder()
		sc.Srv.Handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s answers %d, want %d: %s", path, rec.Code, want, rec.Body)
		}
	}
}

// TestStart_WithoutItsSettings holds that the server does not start when it
// cannot read its settings, among them the key and the forced sign-in that
// protect it.
func TestStart_WithoutItsSettings(t *testing.T) {
	for name, tt := range map[string]struct {
		write func(path string) error
		want  string
	}{
		"credentials that cannot be resolved": {
			write: func(path string) error {
				return os.WriteFile(path, []byte("WALLFACER_SECRET_STORE=keyring\nWALLFACER_SECRET_BUNDLE=invalid\n"), 0o600)
			},
			want: "provider secret storage unavailable",
		},
		"a file that cannot be read": {
			write: func(path string) error { return os.Mkdir(path, 0o700) },
			want:  "read the settings",
		},
		"a server for several people": {
			write: func(path string) error { return os.WriteFile(path, []byte("WALLFACER_CLOUD=true\n"), 0o600) },
			want:  "WALLFACER_CLOUD is set",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			env := filepath.Join(dir, ".env")
			if err := tt.write(env); err != nil {
				t.Fatal(err)
			}
			sc, err := Start(dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: env}, testFS(t), testFS(t))
			if err == nil {
				sc.Shutdown()
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the start fails with %v, want %q", err, tt.want)
			}
		})
	}
}

// TestInitServer_AutoPushBecomesAChoice holds that work which was pushed before is
// pushed by the new version too, and that a choice made since then stays when a
// start was cut short before it had removed the old switch.
func TestInitServer_AutoPushBecomesAChoice(t *testing.T) {
	dir := t.TempDir()
	env, data := filepath.Join(dir, ".env"), filepath.Join(dir, "data")
	m := workspace.NewManager(workspace.Config{Code: computer.New(), ConfigDir: dir, DataDir: data, OpenStore: store.NewFileStore})
	var folders []string
	for _, name := range []string{"chosen", "open"} {
		folder := filepath.Join(dir, name)
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		folders = append(folders, folder)
	}
	here := shipchoice.Shipping{Land: shipchoice.LandHere, Release: shipchoice.ReleaseNone}
	chosen, err := m.Create("", folders[:1], "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(chosen.ID, func(w *workspace.Workspace) error { w.Shipping = here; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create("", folders[1:], ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env, []byte("# mine\nWALLFACER_AUTO_PUSH=true\nWALLFACER_AUTO_PUSH_THRESHOLD=3\nMY_OWN=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sc := startServer(t, dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: data, EnvFile: env}, testFS(t), testFS(t))
	t.Cleanup(sc.Shutdown)
	groups, err := workspace.NewManager(workspace.Config{Code: computer.New(), ConfigDir: dir, DataDir: data, OpenStore: store.NewFileStore}).ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]shipchoice.Land{folders[0]: shipchoice.LandHere, folders[1]: shipchoice.LandPush}
	for _, w := range groups {
		if got := w.ShippingFor(w.Folders[0]).Land; got != want[w.Folders[0]] {
			t.Errorf("work of %s lands by %q, want %q", w.Folders[0], got, want[w.Folders[0]])
		}
	}
	if left, err := os.ReadFile(env); err != nil || string(left) != "# mine\nMY_OWN=1\n" {
		t.Errorf("the settings are now %q, %v", left, err)
	}
}
