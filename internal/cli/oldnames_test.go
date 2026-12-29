// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// Whoever has started v0.8.0 with variables starts this one with the same.
func TestCommand_TakesVariablesWithTheirOldNames(t *testing.T) {
	dir := t.TempDir()
	writeSpecFile(t, filepath.Join(dir, "saved.zip"), "")
	writeSpecFile(t, filepath.Join(dir, "config", "server-api-key", "occupied"), "") // which ends the start
	for name, c := range map[string]struct {
		args, env []string
		want      string
	}{
		"a server for a team": {
			args: []string{"web", "backup", "saved.zip"}, env: []string{"WALLFACER_DATABASE_URL=postgres://127.0.0.1:1/none"},
			want: "file already exists", // and not that there is no database
		},
		"its log": {
			args: []string{"web", "-addr", "127.0.0.1:0"}, env: []string{"NEUTRON_URL=", "WALLFACER_SIGNIN=company"},
			want: `"names":"WALLFACER_SIGNIN is NEUTRON_SIGNIN"`,
		},
		"the log of a board": {
			args: []string{"run", "-no-browser", "-addr", "127.0.0.1:0", "-log-format", "json"}, env: []string{"WALLFACER_SERVER_API_KEY=hush", "WALLFACER_MODEL=opus"},
			want: `"names":"WALLFACER_MODEL is NEUTRON_MODEL, WALLFACER_SERVER_API_KEY is NEUTRON_SERVER_API_KEY"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			code, out := runCommand(t, dir, c.env, c.args...)
			if code != 1 || !strings.Contains(out, c.want) || strings.Contains(out, "hush") {
				t.Errorf("exit code %d, want 1 with %q and no value of a variable; output:\n%s", code, c.want, out)
			}
		})
	}
}
