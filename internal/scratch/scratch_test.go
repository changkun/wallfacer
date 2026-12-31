// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package scratch_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/scratch"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func nothing(context.Context, string) error { return nil }

func mustMake(t *testing.T, place string) *scratch.Folder {
	t.Helper()
	f, err := scratch.Make(t.Context(), place, nothing)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// folders returns the names of the folders in place.
func folders(t *testing.T, place string) []string {
	t.Helper()
	entries, err := os.ReadDir(place)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestMake_RemovesWhatAKilledServerLeft(t *testing.T) {
	const placeVar = "WALLFACER_SCRATCH_TEST_PLACE"
	if place := os.Getenv(placeVar); place != "" { // the process that is killed
		write(t, filepath.Join(mustMake(t, place).Path(), "of an agent", "begun"))
		time.Sleep(10 * time.Minute)
		t.Fatal("nobody has killed the process")
	}
	t.Parallel()
	place := filepath.Join(t.TempDir(), "tmp")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), placeVar+"="+place)
	group, err := procgroup.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	kill := sync.OnceFunc(func() {
		_ = group.Kill() // it only fails when nothing of it runs
		_ = cmd.Wait()   // which is an error after that
	})
	t.Cleanup(kill)
	begun := func() []string {
		found, err := filepath.Glob(filepath.Join(place, "*", "of an agent", "begun"))
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	testwait.Until(t, func() bool { return len(begun()) == 1 }, "the process to write a file")

	beside := mustMake(t, place)
	defer beside.Remove()
	if len(begun()) != 1 {
		t.Fatal("the files of a server that runs are gone")
	}
	kill()
	next := mustMake(t, place)
	defer next.Remove()
	if left, want := folders(t, place), []string{filepath.Base(beside.Path()), filepath.Base(next.Path())}; !sameNames(left, want) {
		t.Errorf("the folders are %q, want those of the servers that run, %q", left, want)
	}
}

func sameNames(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// A server of an earlier version has no lock, and can run with other tasks beside this one.
func TestMake_OfAnEarlierVersion(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	old, recent := filepath.Join(place, "wallfacer-answer-1"), filepath.Join(place, "wallfacer-answer-2")
	write(t, filepath.Join(old, "file"))
	write(t, filepath.Join(recent, "file"))
	before := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the first start leaves no lock in it either
		f := mustMake(t, place)
		if now, want := folders(t, place), []string{filepath.Base(recent), filepath.Base(f.Path())}; !sameNames(now, want) {
			t.Errorf("the folders are %q, want %q", now, want)
		}
		f.Remove()
	}
}

func TestFolder_Remove(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	f := mustMake(t, place)
	write(t, filepath.Join(f.Path(), "folder", "file"))
	f.Remove()
	if left := folders(t, place); len(left) != 0 {
		t.Errorf("after the end there is %q", left)
	}
}

// What the files are not all of can only be undone while they are there. If that fails, they go
// all the same, because the next start could do no more.
func TestMake_UndoesBeforeItRemoves(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	left := filepath.Join(place, "1-left")
	write(t, filepath.Join(left, "file"))
	write(t, filepath.Join(left, folderlock.Name))
	var undone []string
	f, err := scratch.Make(t.Context(), place, func(_ context.Context, folder string) error {
		undone = append(undone, folder)
		if _, err := os.Stat(filepath.Join(folder, "file")); err != nil {
			t.Errorf("the files are gone too early: %v", err)
		}
		return errors.New("not all is undone")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Remove()
	if !slices.Equal(undone, []string{left}) {
		t.Errorf("undone was %q, want %q", undone, left)
	}
	if now := folders(t, place); !slices.Equal(now, []string{filepath.Base(f.Path())}) {
		t.Errorf("the folders are %q", now)
	}
}

// Servers with other tasks can have the same settings, and be started at the same moment.
func TestMake_ManyAtOnce(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	var made [20]*scratch.Folder
	var wg sync.WaitGroup
	for i := range made {
		wg.Go(func() {
			f, err := scratch.Make(t.Context(), place, nothing)
			if err != nil {
				t.Error(err)
				return
			}
			made[i] = f
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	for _, f := range made {
		if _, err := os.Stat(f.Path()); err != nil {
			t.Errorf("the folder of a server that runs: %v", err)
		}
		f.Remove()
	}
}

func TestMake_WaitsForAnotherOneOnlySoLong(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	starts, err := folderlock.Wait(t.Context(), filepath.Join(place, "starts.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer starts.Close()
	soon, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, err := scratch.Make(soon, place, nothing); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("Make = %v, want that the place is in use", err)
	}
}

// Without locks nobody knows which servers run, and nothing is removed that one of them can need.
func TestMake_WithoutLocks(t *testing.T) {
	t.Parallel()
	place := t.TempDir()
	write(t, filepath.Join(place, "1-left", folderlock.Name))
	if err := os.Mkdir(filepath.Join(place, "starts.lock"), 0o755); err != nil { // no file, so there is no lock
		t.Fatal(err)
	}
	f := mustMake(t, place)
	if now, want := folders(t, place), []string{"1-left", "starts.lock", filepath.Base(f.Path())}; !sameNames(now, want) {
		t.Errorf("the folders are %q, want %q", now, want)
	}
	f.Remove()
	if _, err := os.Stat(f.Path()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after the end the folder of the server: %v", err)
	}
}

func TestMake_WhereNoFolderCanBe(t *testing.T) {
	t.Parallel()
	place := filepath.Join(t.TempDir(), "tmp")
	write(t, place)
	if _, err := scratch.Make(t.Context(), place, nothing); err == nil || !strings.Contains(err.Error(), place) {
		t.Errorf("Make = %v, want an error that names %s", err, place)
	}
}
