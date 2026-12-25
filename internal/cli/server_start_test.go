// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitServer_NoAddress holds that a start on an address that this machine
// does not have, one reserved for documentation, fails and says why.
func TestInitServer_NoAddress(t *testing.T) {
	dir := t.TempDir()
	sc, err := initServer(dir, ServerConfig{LogFormat: "text", Addr: "192.0.2.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}, testFS(t), testFS(t))
	if err == nil {
		sc.Shutdown()
		t.Fatal("the server listens on an address that is not of this machine")
	}
	if !strings.HasPrefix(err.Error(), "listen: ") {
		t.Errorf("the start fails with %v", err)
	}
}

// TestInitServer_WithoutItsSettings holds that the server does not start when it
// cannot read its settings, among them the key and the forced sign-in that
// protect it.
func TestInitServer_WithoutItsSettings(t *testing.T) {
	for name, tt := range map[string]struct {
		write func(path string) error
		want  string
	}{
		"credentials that cannot be resolved": {
			write: func(path string) error {
				return os.WriteFile(path, []byte("WALLFACER_CLOUD=true\nWALLFACER_SECRET_STORE=keyring\nWALLFACER_SECRET_BUNDLE=invalid\n"), 0o600)
			},
			want: "provider secret storage unavailable",
		},
		"a file that cannot be read": {
			write: func(path string) error { return os.Mkdir(path, 0o700) },
			want:  "read the settings",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			env := filepath.Join(dir, ".env")
			if err := tt.write(env); err != nil {
				t.Fatal(err)
			}
			sc, err := initServer(dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: env}, testFS(t), testFS(t))
			if err == nil {
				sc.Shutdown()
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the start fails with %v, want %q", err, tt.want)
			}
		})
	}
}
