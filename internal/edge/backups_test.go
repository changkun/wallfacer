// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A person chooses a folder in the settings and has a backup made.
func TestBackupFromTheSettings(t *testing.T) {
	s := newWorkspaceServer(t)
	at := s.open().URL + "/api/backup"
	var now backupSettings
	if status, _ := ask(t, http.MethodGet, at, nil, &now); status != http.StatusOK || now != (backupSettings{}) {
		t.Fatalf("before anything is chosen: %d %+v", status, now)
	}

	folder := t.TempDir()
	for _, tt := range []struct {
		method string
		body   map[string]any
		status int
		code   string
	}{
		{http.MethodPost, nil, http.StatusConflict, "backup_not_chosen"},
		{http.MethodPatch, map[string]any{"daily": true}, http.StatusConflict, "backup_not_chosen"},
		{http.MethodPatch, map[string]any{"folder": filepath.Join(folder, "none")}, http.StatusUnprocessableEntity, "backup_no_folder"},
		{http.MethodPatch, map[string]any{"folder": s.configDir}, http.StatusUnprocessableEntity, "backup_inside"},
	} {
		if status, code := ask(t, tt.method, at, tt.body, nil); status != tt.status || code != tt.code {
			t.Errorf("%s %v: %d %s, want %d %s", tt.method, tt.body, status, code, tt.status, tt.code)
		}
	}

	if status, code := ask(t, http.MethodPatch, at, map[string]any{"folder": " " + folder + " "}, &now); status != http.StatusOK || now.Folder != folder || now.Daily {
		t.Fatalf("a good folder: %d %s %+v", status, code, now)
	}
	if status, code := ask(t, http.MethodPost, at, nil, &now); status != http.StatusOK || !now.Making && now.Last == nil {
		t.Fatalf("back up: %d %s %+v", status, code, now)
	}
	waittest.For(t, testwait.Limit, func() bool {
		ask(t, http.MethodGet, at, nil, &now)
		return !now.Making
	})
	if now.Last == nil || now.Fault != "" {
		t.Fatalf("after it: %+v", now)
	}
	if info, err := os.Stat(now.Last.File); err != nil || info.Size() != now.Last.Bytes || filepath.Dir(now.Last.File) != folder {
		t.Errorf("the file is %+v, %v", now.Last, err)
	}
}

// The home folder can be written as the shell writes it.
func TestBackupIntoAFolderOfTheHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.Mkdir(filepath.Join(home, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	var now backupSettings
	if _, code := ask(t, http.MethodPatch, newWorkspaceServer(t).open().URL+"/api/backup", map[string]any{"folder": "~/backups"}, &now); now.Folder != filepath.Join(home, "backups") {
		t.Errorf("got %+v %s", now, code)
	}
}

// The disk for the daily backups is not connected, and nobody looks at the settings.
func TestADailyBackupThatFailsReachesAnOpenPage(t *testing.T) {
	withoutAgents(t) // and the program with which the system shows a message
	s := newWorkspaceServer(t)
	writeFile(t, filepath.Join(s.configDir, "backup.json"), `{"folder":"`+filepath.ToSlash(filepath.Join(t.TempDir(), "gone"))+`","daily":true}`)
	srv := s.open()
	var n notice.Notice
	if err := json.Unmarshal(listenTo(t, srv.URL+"/api/notices/stream", "notice")(), &n, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if n.Title != "The daily backup failed" || n.Text != "Its folder is not there. Connect its disk, or choose another folder" || n.Path != "/settings?tab=backup" {
		t.Errorf("the person is told %+v", n)
	}
	var now backupSettings
	if ask(t, http.MethodGet, srv.URL+"/api/backup", nil, &now); now.Fault != backup.Gone || time.Since(now.FailedAt) > time.Minute || !now.Daily {
		t.Errorf("the settings say %+v", now)
	}
}
