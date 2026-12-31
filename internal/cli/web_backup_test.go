// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/signin/signintest"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// Who runs a server saves it while it runs, and gets it back in another database. Whoever
// was signed in still is.
func TestCommand_WebBackupAndRestore(t *testing.T) {
	first, second, dir, daily := postgrestest.URL(t), postgrestest.URL(t), t.TempDir(), t.TempDir()
	ids, company := lateretest.NewService(t), signintest.New(t)
	var ada *visitor
	t.Run("the server that is saved", func(t *testing.T) {
		web := startWebOf(t, ids, company, "WALLFACER_DATABASE_URL="+first, "WALLFACER_BACKUP_DIR="+daily)
		ada = arrive(t, web, company, "Ada")
		ada.ask(t, http.MethodPost, "/api/o", `{"name": "The Team"}`, nil)
		if code, out := runCommand(t, dir, nil, "web", "backup", "saved.zip"); code != 0 || !strings.Contains(out, "Saved ") || !strings.Contains(out, "saved.zip") {
			t.Fatalf("backup: %d %s", code, out)
		}
		if code, out := runCommand(t, dir, nil, "web", "backup"); code != 0 || !strings.Contains(out, "wallfacer-server-") {
			t.Errorf("backup without a name: %d %s", code, out)
		}
		if code, out := runCommand(t, dir, nil, "web", "restore", "saved.zip"); code != 1 || !strings.Contains(out, "Make a new database") || !strings.Contains(out, "Nothing was changed.") {
			t.Errorf("restore over the server: %d %s", code, out)
		}
		testwait.For(t, func() bool {
			made, err := filepath.Glob(filepath.Join(daily, "wallfacer-server-daily-*.zip"))
			return err == nil && len(made) == 1
		})
	})
	t.Setenv("WALLFACER_DATABASE_URL", second)
	if code, out := runCommand(t, dir, nil, "web", "restore", "saved.zip"); code != 0 || !strings.Contains(out, "Restored ") {
		t.Fatalf("restore: %d %s", code, out)
	}
	t.Run("the server after it", func(t *testing.T) {
		ada.web = startWebOf(t, ids, company, "WALLFACER_DATABASE_URL="+second)
		var me struct {
			Name          string
			Organizations []struct{ Name string }
		}
		ada.ask(t, http.MethodGet, "/api/me/profile", "", &me)
		if me.Name != "Ada" || !slices.ContainsFunc(me.Organizations, func(o struct{ Name string }) bool { return o.Name == "The Team" }) {
			t.Errorf("got %+v", me)
		}
	})
}

// A folder that cannot be used is said in the log, and is no reason to stop: this server
// comes as far as to its address, which is taken.
func TestCommand_WebWithAWrongFolderForBackups(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupied.Close() }()
	webSettings(t, map[string]string{"WALLFACER_DATABASE_URL": postgrestest.URL(t), "WALLFACER_BACKUP_DIR": filepath.Join(t.TempDir(), "none")})
	_, out := runCommand(t, t.TempDir(), nil, "web", "-addr", occupied.Addr().String())
	for _, want := range []string{"the folder of WALLFACER_BACKUP_DIR cannot be used", "there is no such folder", "address already in use"} {
		if !strings.Contains(out, want) {
			t.Errorf("the log lacks %q: %s", want, out)
		}
	}
}
