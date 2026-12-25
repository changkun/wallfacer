// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"path/filepath"
	"testing"
	"time"
)

// TestBuildFiles_BrokenWorkspace verifies that when workspaceMtime fails
// (non-existent directory), buildFiles returns a non-zero mtime close to
// time.Now() rather than the zero value. A zero mtime would make the cache
// freshness check (!mtime.After(entry.rootMTime)) never hold, forcing a
// rebuild on every read.
func TestBuildFiles_BrokenWorkspace(t *testing.T) {
	t.Parallel()
	// Use a path guaranteed not to exist so os.Stat returns an error.
	ws := filepath.Join(t.TempDir(), "nonexistent")

	before := time.Now()
	_, mt := buildFiles(ws)

	if mt.IsZero() {
		t.Fatal("mtime must not be zero when workspaceMtime fails; got zero value (year 0001)")
	}
	if mt.Before(before) {
		t.Errorf("mtime %v predates test start %v; expected it to be close to time.Now()", mt, before)
	}
}
