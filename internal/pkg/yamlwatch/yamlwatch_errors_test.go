// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package yamlwatch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func TestWatchWithoutADirectoryDoesNothing(t *testing.T) {
	stop, err := Watch(t.Context(), "test", "", func() { t.Error("onChange ran") })
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	stop()
}

func TestWatchReportsADirectoryItCannotCreate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stop, err := Watch(t.Context(), "test", filepath.Join(file, "agents"), func() { t.Error("onChange ran") })
	if err == nil {
		t.Error("Watch returned no error for a directory below a file")
	}
	stop()
}

func TestWatchReportsADirectoryItCannotRead(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop the watch here")
	}
	dir := filepath.Join(t.TempDir(), "agents")
	if err := os.Mkdir(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	stop, err := Watch(t.Context(), "test", dir, func() { t.Error("onChange ran") })
	if err == nil {
		t.Error("Watch returned no error for a directory it cannot read")
	}
	stop()
}

// TestRunContinuesAfterAnError checks that an error the watcher reports, such
// as a queue that overflowed, does not end the watch, and that the watcher
// closing either channel does.
func TestRunContinuesAfterAnError(t *testing.T) {
	for _, closed := range []string{"events", "errors"} {
		t.Run(closed+" closed", func(t *testing.T) {
			events, errs := make(chan fsnotify.Event), make(chan error)
			changed := make(chan struct{}, 1)
			done := make(chan struct{})
			go func() {
				defer close(done)
				run(t.Context(), events, errs, "test", "agents", func() { changed <- struct{}{} })
			}()
			errs <- errors.New("queue overflow")
			events <- fsnotify.Event{Name: "a.yaml", Op: fsnotify.Write}
			select {
			case <-changed:
			case <-time.After(5 * time.Second):
				t.Error("a change after the error did not reach onChange")
			}
			if closed == "events" {
				close(events)
			} else {
				close(errs)
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("the loop still runs after the watcher closed")
			}
		})
	}
}

// TestWatchSurvivesAPanicInOnChange checks that a reload that panics is not
// the last one: the next change runs onChange again.
func TestWatchSurvivesAPanicInOnChange(t *testing.T) {
	dir := t.TempDir()
	calls := make(chan int32, 16)
	var n atomic.Int32
	stop, err := Watch(t.Context(), "test", dir, func() {
		i := n.Add(1)
		calls <- i
		if i == 1 {
			panic("reload failed")
		}
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()
	for want := int32(1); want <= 2; want++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.yaml", want)), []byte("slug: x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		select {
		case <-calls:
		case <-time.After(5 * time.Second):
			t.Fatalf("change %d did not reach onChange", want)
		}
	}
}

// TestStopCancelsAPendingReload stops the watcher right after a change, while
// the debounce for it is still running. The reload must not run after that:
// its owner may be gone.
func TestStopCancelsAPendingReload(t *testing.T) {
	dir := t.TempDir()
	var fired atomic.Int32
	stop, err := Watch(t.Context(), "test", dir, func() { fired.Add(1) })
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	// Each write starts the debounce again, so one is pending at the end.
	for i := range 10 {
		if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte{byte('a' + i)}, 0o600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(debounceInterval / 20)
	}
	stop()
	before := fired.Load()
	time.Sleep(2 * debounceInterval)
	if after := fired.Load(); after != before {
		t.Errorf("onChange ran %d times after stop", after-before)
	}
}
