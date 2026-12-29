// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/edge/edgetest"
)

// A person who tries something out does not want it beside their own work.
func TestCommand_RunInAFolderOfItsOwn(t *testing.T) {
	mine, other := t.TempDir(), filepath.Join(t.TempDir(), "try")
	ownSignIn(t)
	t.Setenv("DATA_DIR", filepath.Join(mine, "tasks"))
	t.Setenv("ENV_FILE", filepath.Join(mine, "my.env"))
	for name, content := range map[string]string{
		".env":             "NEUTRON_HOST_CLAUDE_BINARY=" + filepath.Join(other, ".env") + "\nNEUTRON_SERVER_API_KEY=key-of-the-other\nAUTH_URL=http://127.0.0.1:1\n",
		"agents/mine.yaml": "slug: mine\ntitle: An agent of this folder\n",
	} {
		path := filepath.Join(other, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := startCommand(t, func(addr string) {
		RunServer(mine, []string{"-no-browser", "-addr", addr, "-home", other}, nil, edgetest.Console(), edgetest.Docs())
	})
	s.key = "key-of-the-other"
	if resp, body := s.do(t, http.MethodGet, "/api/agents", ""); resp.StatusCode != http.StatusOK || !strings.Contains(body, "An agent of this folder") {
		t.Errorf("agents = %d %s, want that of the folder", resp.StatusCode, body)
	}
	if left, err := os.ReadDir(mine); err != nil || len(left) > 0 {
		t.Errorf("the first folder has %v (%v), want nothing", left, err)
	}
	if _, err := os.Stat(filepath.Join(other, "data", "format.json")); err != nil {
		t.Errorf("the tasks are elsewhere: %v", err)
	}
}

func TestCommand_WhereThingsAre(t *testing.T) {
	usual, other := t.TempDir(), t.TempDir()
	type place struct{ config, data, env string }
	for name, tt := range map[string]struct {
		vars map[string]string
		args []string
		want place
	}{
		"in one folder":                   {want: place{usual, filepath.Join(usual, "data"), filepath.Join(usual, ".env")}},
		"in another one":                  {args: []string{"-home", other}, want: place{other, filepath.Join(other, "data"), filepath.Join(other, ".env")}},
		"with a part elsewhere":           {args: []string{"-data", filepath.Join(other, "d")}, want: place{usual, filepath.Join(other, "d"), filepath.Join(usual, ".env")}},
		"in another one, with a part":     {args: []string{"-home", other, "-env-file", filepath.Join(usual, "e")}, want: place{other, filepath.Join(other, "data"), filepath.Join(usual, "e")}},
		"with parts that variables name":  {vars: map[string]string{"DATA_DIR": filepath.Join(other, "d"), "ENV_FILE": filepath.Join(other, "e")}, want: place{usual, filepath.Join(other, "d"), filepath.Join(other, "e")}},
		"typed, whatever a variable says": {vars: map[string]string{"DATA_DIR": filepath.Join(usual, "d"), "ENV_FILE": filepath.Join(usual, "e")}, args: []string{"-home", other}, want: place{other, filepath.Join(other, "data"), filepath.Join(other, ".env")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATA_DIR", tt.vars["DATA_DIR"])
			t.Setenv("ENV_FILE", tt.vars["ENV_FILE"])
			out := captureStdout(func() { RunDoctor(usual, tt.args) })
			for _, line := range []string{"Config directory:  " + tt.want.config, "Data directory:    " + tt.want.data, "Env file:          " + tt.want.env} {
				if !strings.Contains(out, line+"\n") {
					t.Errorf("the answer has no line %q:\n%s", line, out)
				}
			}
		})
	}
}
