// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package running_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/running"
)

func take(t *testing.T, data string) *running.Server {
	t.Helper()
	s, err := running.Take(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheSecondIsToldWhereTheFirstAnswers(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	first := take(t, data)
	console := httptest.NewServer(http.NotFoundHandler())
	defer console.Close()
	first.AnswersAt(console.URL)

	_, err := running.Take(data)
	if there, ok := errors.AsType[*running.Elsewhere](err); !ok || there.URL != console.URL {
		t.Fatalf("a second server got %v, want the address of the first", err)
	}
	other := take(t, t.TempDir()) // the tasks of another folder are free
	other.Close()

	// A server that is killed lets go of the lock and leaves its address.
	first.Close()
	next := take(t, data)
	defer next.Close()
	if _, err := os.Stat(filepath.Join(data, running.Name, "address")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the address of the server before is still there: %v", err)
	}
}

// The system holds the lock of a process that was killed for some more milliseconds. Nobody
// must be led to its address.
func TestAStartWaitsForAServerThatWasKilled(t *testing.T) {
	data := t.TempDir()
	first := take(t, data)
	dying := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		first.Close()
		panic(http.ErrAbortHandler)
	}))
	defer dying.Close()
	first.AnswersAt(dying.URL)
	take(t, data).Close()
}

func TestAStartWaitsForAServerThatEnds(t *testing.T) {
	data := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		first := take(t, data)
		first.AnswersAt("http://localhost:8080")
		first.Leave()
		go func() {
			time.Sleep(5 * time.Second)
			first.Close()
		}()
		began := time.Now()
		take(t, data).Close()
		if waited := time.Since(began); waited < 5*time.Second || waited > 6*time.Second {
			t.Errorf("the start went on after %v, want the end of the other server at 5s", waited)
		}
	})
}

func TestAStartGivesUpOnAServerThatDoesNotEnd(t *testing.T) {
	data := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		first := take(t, data)
		defer first.Close()
		began := time.Now()
		if _, err := running.Take(data); !errors.Is(err, running.ErrBusy) {
			t.Errorf("got %v, want ErrBusy", err)
		}
		if waited := time.Since(began); waited > time.Minute {
			t.Errorf("the start waited %v", waited)
		}
	})
}

// Where nothing can be locked, a server starts as before.
func TestADiskWithoutLocks(t *testing.T) {
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, running.Name, folderlock.Name), 0o755); err != nil {
		t.Fatal(err)
	}
	first := take(t, data)
	defer first.Close()
	first.AnswersAt("http://localhost:8080")
	take(t, data).Close()
}

// An address that cannot be written stops nobody, and one that cannot be read is said.
func TestAnAddressThatIsNoFile(t *testing.T) {
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, running.Name, "address", "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	first := take(t, data)
	defer first.Close()
	first.AnswersAt("http://localhost:8080")
	if _, err := running.Take(data); err == nil || errors.Is(err, running.ErrBusy) {
		t.Errorf("a second server got %v, want why the address cannot be read", err)
	}
}

func TestADataFolderThatIsAFile(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(data, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := running.Take(data); err == nil {
		t.Error("a file was taken as a data folder")
	}
}
