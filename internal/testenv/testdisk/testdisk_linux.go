// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testdisk

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// WantSynced fails the test when a part of a file is only in the memory of the system, so
// that a loss of power now would take it. It skips the test where the system does not say
// that, as on a file system in memory.
func WantSynced(t testing.TB, file string) {
	t.Helper()
	probe := filepath.Join(t.TempDir(), "probe")
	written := os.WriteFile(probe, []byte("x"), 0o600)
	if pages, err := inMemoryOnly(probe); err != nil || pages == 0 {
		t.Skipf("the system does not say what of a file is on the disk: %v", errors.Join(written, err))
	}
	if pages, err := inMemoryOnly(file); err != nil || pages > 0 {
		t.Errorf("a loss of power would take %d pages of %s: %v", pages, file, err)
	}
}

// inMemoryOnly returns how many pages of a file are not on the disk yet.
func inMemoryOnly(file string) (pages uint64, err error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }() // it was only read
	var cache unix.Cachestat_t
	err = unix.Cachestat(uint(f.Fd()), &unix.CachestatRange{}, &cache, 0)
	return cache.Dirty + cache.Writeback, err
}
