// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backupfile_test

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/backupfile"
)

func says(text string) func(io.Writer) error {
	return func(to io.Writer) error {
		_, err := io.WriteString(to, text)
		return err
	}
}

func names(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}

func TestAFileIsCompleteOrAbsent(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "b.zip")
	broken := errors.New("the reading failed")
	if _, err := backupfile.Write(file, func(to io.Writer) error { return errors.Join(says("half")(to), broken) }); !errors.Is(err, broken) {
		t.Errorf("a backup that failed: %v", err)
	}
	if left := names(t, folder); len(left) != 0 {
		t.Errorf("it left %v", left)
	}

	taken := filepath.Join(folder, "taken.zip")
	if _, err := backupfile.Write(taken, func(io.Writer) error { return os.Mkdir(taken, 0o700) }); err == nil || !strings.Contains(err.Error(), taken) {
		t.Errorf("a folder with its name came in between: %v", err)
	}
	if left := names(t, folder); !slices.Equal(left, []string{"taken.zip"}) {
		t.Errorf("it left %v", left)
	}

	n, err := backupfile.Write(file, func(to io.Writer) error {
		if left := names(t, folder); slices.Contains(left, "b.zip") {
			t.Errorf("a file that is not complete has its name: %v", left)
		}
		return says("whole")(to)
	})
	if err != nil || n != 5 {
		t.Fatalf("%d bytes, %v", n, err)
	}
	if info, err := os.Stat(file); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("others can read it: %v, %v", info, err)
	}
	if _, err := backupfile.Write(file, says("another")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over another one: %v", err)
	}
	if text, err := os.ReadFile(file); err != nil || string(text) != "whole" {
		t.Errorf("the file is %q, %v", text, err)
	}
}

func TestAFolderThatCannotBeUsed(t *testing.T) {
	folder := t.TempDir()
	if err := backupfile.Try(folder); err != nil {
		t.Error(err)
	}
	if left := names(t, folder); len(left) != 0 {
		t.Errorf("the try left %v", left)
	}
	none := filepath.Join(folder, "none")
	if err := backupfile.Try(none); !errors.Is(err, backupfile.ErrNoFolder) {
		t.Errorf("a missing folder: %v", err)
	}
	if err := backupfile.DeleteOld(none, time.Now(), "own-"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old ones of a missing folder: %v", err)
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return // there, nothing is refused
	}
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := backupfile.Try(folder); !errors.Is(err, backupfile.ErrNoRight) {
		t.Errorf("a folder that is read only: %v", err)
	}
}

// Only a complete backup of that day counts, and only one that is made each day.
func TestADayHasItsBackup(t *testing.T) {
	folder, now := t.TempDir(), time.Date(2026, 12, 27, 0, 0, 1, 0, time.Local)
	for name, want := range map[string]bool{
		"own-2026-12-26-235959.zip":         false,
		".own-2026-12-27-100000.zip.1.part": false,
		"other-2026-12-27-100000.zip":       false,
		"own-2026-12-27.zip":                false,
		"own-2026-12-27-100000.zip.sig":     false,
		backupfile.Name("own-", now):        true,
		backupfile.Name("old-", now):        true,
	} {
		file := filepath.Join(folder, name)
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := backupfile.HasDay(folder, now, "own-", "old-"); err != nil || got != want {
			t.Errorf("with %s: %v, %v", name, got, err)
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := backupfile.HasDay(filepath.Join(folder, "none"), now, "own-"); !errors.Is(err, backupfile.ErrNoFolder) {
		t.Errorf("a missing folder: %v", err)
	}
}

func TestTheLastSevenStay(t *testing.T) {
	folder, now := t.TempDir(), time.Now()
	put := func(name string, age time.Duration) {
		file := filepath.Join(folder, name)
		if err := errors.Join(os.WriteFile(file, nil, 0o600), os.Chtimes(file, now.Add(-age), now.Add(-age))); err != nil {
			t.Fatal(err)
		}
	}
	const day = 24 * time.Hour
	want := []string{".own-b.zip.2.part", "other-2020-01-01-000000.zip", "own-mine.zip"}
	for _, name := range want {
		put(name, time.Hour)
	}
	put(".own-a.zip.1.part", 2*day)
	put(".old-a.zip.1.part", 2*day)
	for i := range 10 {
		start := "own-"
		if i > 3 { // the program had another name then
			start = "old-"
		}
		name := backupfile.Name(start, now.Add(time.Duration(-i)*day))
		put(name, time.Duration(i)*day)
		if i < 7 {
			want = append(want, name)
		}
	}
	if err := backupfile.DeleteOld(folder, now, "own-", "old-"); err != nil {
		t.Fatal(err)
	}
	got := names(t, folder)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("there are\n%s, want\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A folder with that name cannot be deleted, and the others are.
	stuck := filepath.Join(folder, "own-2020-01-01-000000.zip")
	if err := errors.Join(os.Mkdir(stuck, 0o700), os.WriteFile(filepath.Join(stuck, "x"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	put("own-2020-01-02-000000.zip", day)
	if err := backupfile.DeleteOld(folder, now, "own-", "old-"); err == nil || !strings.Contains(fmt.Sprint(err), stuck) {
		t.Errorf("what stays is not named: %v", err)
	}
	if left := names(t, folder); slices.Contains(left, "own-2020-01-02-000000.zip") {
		t.Errorf("one that could be deleted is still there: %v", left)
	}
}
