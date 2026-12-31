// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package running lets one server have the tasks of a data folder, and says to a second
// one where the first answers.
//
// Two servers with the same tasks would each keep them in memory, write over what the
// other has written, and put two agents to work in one working copy.
package running

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Name is the folder in a data folder that this package uses. What is in it is about one
// computer at one moment, so it belongs into no backup.
const Name = "running"

const addressFile = "address"

const (
	// patience is how long a start waits for a server that does not answer yet or no more.
	// One that ends stops its agents and writes what it has, which takes seconds as a rule.
	patience = 15 * time.Second
	interval = 100 * time.Millisecond
)

// ErrBusy is that a server with the same data neither answers nor lets go of it.
var ErrBusy = errors.New("another Wallfacer with this folder is still starting or ending; try again in a moment")

// Elsewhere is that a server with the same data runs already.
type Elsewhere struct{ URL string }

func (e *Elsewhere) Error() string { return "Wallfacer runs with this folder already, at " + e.URL }

// A Server is the one that has a data folder.
type Server struct {
	dir  string
	lock *folderlock.Lock // nil on a disk that has no locks
}

// Take gives the data folder to this server, or fails with [Elsewhere] or [ErrBusy]. It
// waits for a server that is about to end, so that one can be started again at once.
//
// A disk without locks is no reason not to start.
func Take(data string) (*Server, error) {
	dir := filepath.Join(data, Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	for end, told := time.Now().Add(patience), false; ; time.Sleep(interval) {
		// The lock is for whoever has a folder alone; nothing is replaced here.
		lock, err := folderlock.Replace(dir)
		if !errors.Is(err, folderlock.ErrInUse) {
			if err != nil {
				logger.Main.Warn("nothing keeps a second Wallfacer from the same tasks", "error", err)
			}
			s := &Server{dir: dir, lock: lock}
			s.Leave() // a server that crashed has left its address
			return s, nil
		}
		address, err := wholefile.Read(filepath.Join(dir, addressFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("find the Wallfacer that runs with %s: %w", data, err)
		}
		if err == nil && answers(string(address)) {
			return nil, &Elsewhere{URL: string(address)}
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("%s: %w", data, ErrBusy)
		}
		if !told {
			logger.Main.Info("waiting for another Wallfacer with this folder that starts or ends", "folder", data)
			told = true
		}
	}
}

// Alone takes a data folder for a moment in which no server may have it, such as that of a move.
// It does not wait: it fails with [folderlock.ErrInUse] while one has it. A folder that no server
// has had yet needs no lock, and there is none then.
func Alone(data string) (*folderlock.Lock, error) {
	lock, err := folderlock.Replace(filepath.Join(data, Name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return lock, err
}

// answers reports whether a server is at an address. The system needs a moment to put away
// one that was killed, and until then its lock is held and its address is there.
func answers(address string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return false
	}
	resp, err := otel.HTTPClient().Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close() // a HEAD has none
	return true
}

// AnswersAt says where a browser on this computer finds the server.
func (s *Server) AnswersAt(url string) {
	if err := wholefile.Write(filepath.Join(s.dir, addressFile), []byte(url), 0o600); err != nil {
		logger.Main.Warn("a second Wallfacer with this folder will not find this one", "error", err)
	}
}

// Leave says that the server is about to end, so that a new one waits for it and does not
// lead anybody to it.
func (s *Server) Leave() {
	if err := os.Remove(filepath.Join(s.dir, addressFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Main.Warn("a second Wallfacer with this folder will look for one that has ended", "error", err)
	}
}

// Close gives the data folder to the next server.
func (s *Server) Close() { s.lock.Close() }
