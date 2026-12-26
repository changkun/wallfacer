// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"

	"latere.ai/x/wallfacer/internal/backup"
)

// While a program deletes a file, as the server does with its own, Windows lets nobody read
// it who does not allow for that, and Go does not. A backup waits for it, and says so when
// the file never comes free.
func TestABackupWaitsForAFileThatIsBusy(t *testing.T) {
	const second = time.Second
	for _, c := range []struct {
		name string
		held time.Duration
		want error
	}{
		{"for a moment", 2 * second, nil},
		{"for good", time.Hour, windows.ERROR_SHARING_VIOLATION},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := aPlace(t)
			busy := filepath.Join(p.Config, "workspaces.json")
			name, err := windows.UTF16PtrFromString(busy)
			if err != nil {
				t.Fatal(err)
			}
			to := filepath.Join(t.TempDir(), "b.zip")
			synctest.Test(t, func(t *testing.T) {
				file, err := windows.CreateFile(name, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.ReadFile(busy); !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
					t.Errorf("the file is not busy: %v", err)
				}
				free := make(chan struct{})
				go func() {
					defer close(free)
					time.Sleep(c.held)
					_ = windows.CloseHandle(file)
				}()
				defer func() { <-free }() // else the clock of the test stops before the file is free
				began := time.Now()
				_, err = backup.Write(t.Context(), p, to, backup.Options{})
				if !errors.Is(err, c.want) {
					t.Errorf("after %s: %v", time.Since(began), err)
				}
				if waited := time.Since(began); waited == 0 {
					t.Errorf("the backup did not wait; it has the file as %q", contentsOf(t, to)["workspaces.json"])
				}
			})
		})
	}
}
