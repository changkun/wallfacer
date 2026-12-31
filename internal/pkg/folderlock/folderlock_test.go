// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package folderlock_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/folderlock"
)

func TestAFolderIsReplacedOnlyWhileNobodyUsesIt(t *testing.T) {
	dir := t.TempDir()
	first, err := folderlock.Use(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := folderlock.Use(dir)
	if err != nil {
		t.Fatalf("a second program cannot use the folder: %v", err)
	}
	first.Close()
	if _, err := folderlock.Replace(dir); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("a folder in use can be replaced: %v", err)
	}
	second.Close()

	alone, err := folderlock.Replace(dir)
	if err != nil {
		t.Fatalf("a folder that nobody uses cannot be replaced: %v", err)
	}
	if _, err := folderlock.Use(dir); !errors.Is(err, folderlock.ErrInUse) {
		t.Errorf("a folder that is being replaced can be used: %v", err)
	}
	alone.Close()
	again, err := folderlock.Use(dir)
	if err != nil {
		t.Fatalf("a folder that was replaced cannot be used: %v", err)
	}
	again.Close()
}

// A process has the open files of the one that starts it until it runs its own program.
func TestALockEndsAlthoughAProcessIsBeingStarted(t *testing.T) {
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-done:
				return
			default:
				_ = exec.Command(program, "-test.run=^$").Run() // only its start is of interest
			}
		}
	}()
	defer func() { close(done); <-ended }()

	dir := t.TempDir()
	for range 20_000 {
		alone, err := folderlock.Replace(dir)
		if err != nil {
			t.Fatalf("a folder that nobody uses any more cannot be replaced: %v", err)
		}
		alone.Close()
		user, err := folderlock.Use(dir)
		if err != nil {
			t.Fatalf("a folder that was replaced cannot be used: %v", err)
		}
		user.Close()
	}
}

func TestAFolderThatIsNotThereHasNoLock(t *testing.T) {
	if _, err := folderlock.Use(filepath.Join(t.TempDir(), "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v", err)
	}
}

func TestAFileIsForOneAtATime(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sign-in.lock")
	first, err := folderlock.Wait(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	soon, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	if _, err := folderlock.Wait(soon, file); !errors.Is(err, folderlock.ErrInUse) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second one gets the file, or is not told why not: %v", err)
	}

	next := make(chan error, 1)
	go func() {
		second, err := folderlock.Wait(t.Context(), file)
		second.Close()
		next <- err
	}()
	first.Close()
	if err := <-next; err != nil {
		t.Errorf("the one who waited does not get it: %v", err)
	}
}
