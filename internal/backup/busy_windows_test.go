// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup_test

import (
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"

	"latere.ai/x/wallfacer/internal/backup"
)

// Another program can have a file for itself, as a virus scanner has it for a moment. A
// backup waits for it, and says so when the file never comes free.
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
			name, err := windows.UTF16PtrFromString(filepath.Join(p.Config, "workspaces.json"))
			if err != nil {
				t.Fatal(err)
			}
			to := filepath.Join(t.TempDir(), "b.zip")
			synctest.Test(t, func(t *testing.T) {
				file, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
				if err != nil {
					t.Fatal(err)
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
			})
		})
	}
}
