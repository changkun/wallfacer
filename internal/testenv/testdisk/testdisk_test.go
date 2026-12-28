// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testdisk_test

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/testenv/testdisk"
)

// recorder notes that a test would have failed, or been skipped.
type recorder struct {
	testing.TB
	dir             string // empty: one of the test
	failed, skipped bool
}

func (r *recorder) Errorf(string, ...any) { r.failed = true }

func (r *recorder) Skipf(format string, args ...any) {
	if r.dir == "" {
		r.TB.Skipf(format, args...)
	}
	r.skipped = true
}

func (r *recorder) TempDir() string {
	if r.dir != "" {
		return r.dir
	}
	return r.TB.TempDir()
}

func TestWantSynced(t *testing.T) {
	dir := t.TempDir()
	written, synced := filepath.Join(dir, "written"), filepath.Join(dir, "synced")
	if err := os.WriteFile(written, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := wholefile.WriteSync(synced, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]bool{written: true, synced: false, filepath.Join(dir, "none"): true} {
		r := &recorder{TB: t}
		if testdisk.WantSynced(r, file); r.failed != want {
			t.Errorf("%s: the test fails = %v, want %v", filepath.Base(file), r.failed, want)
		}
	}
	r := &recorder{TB: t, dir: filepath.Join(dir, "none")}
	if testdisk.WantSynced(r, synced); !r.skipped || r.failed {
		t.Errorf("where nothing can be seen the test is skipped = %v and fails = %v", r.skipped, r.failed)
	}
}
