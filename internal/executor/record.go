// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// Record says which processes an agent has, in a file for as long as something of them
// runs. An agent is in a group of its own, so it does not end with a server that dies.
type Record struct {
	Name   string         `json:"name"` // of the agent, for a person who looks at the file
	Agent  procgroup.Mark `json:"agent"`
	Server procgroup.Mark `json:"server"` // that has started it

	file string // empty when it is in none
}

// Remember writes the record of an agent that was just started, or of another program that is not
// to outlive its server. It is nil where processes have no marks.
func Remember(dir, name string, pid int) (*Record, error) {
	agent, err := procgroup.MarkOf(pid)
	if errors.Is(err, errors.ErrUnsupported) {
		return nil, nil
	}
	server, ofServer := procgroup.MarkOf(os.Getpid())
	if err := errors.Join(err, ofServer); err != nil {
		return nil, err
	}
	r := &Record{Name: name, Agent: agent, Server: server}
	if dir == "" {
		return r, nil
	}
	r.file = filepath.Join(dir, strconv.Itoa(pid)+".json")
	err = os.MkdirAll(dir, 0o755)
	if err == nil {
		err = wholefile.WriteJSON(r.file, r, 0o600)
	}
	if err != nil {
		return nil, fmt.Errorf("write down that %s runs: %w", name, err)
	}
	return r, nil
}

// End ends what still runs of the agent. The record stays when something does not end, for
// the next server.
func (r *Record) End() error {
	if r == nil {
		return nil
	}
	if err := r.Agent.EndGroup(farewell); err != nil {
		return err
	}
	if r.file == "" {
		return nil
	}
	return os.Remove(r.file)
}

// EndLeftovers ends the agents whose server is gone, by the records in dir, and what they
// have started. A server calls it before anything goes on that such an agent may still work
// on. The agents of a server that runs are left alone: one with other tasks can have the
// same settings, and thereby the same folder.
func EndLeftovers(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Runner.Warn("agents of a server that has died may still run", "error", err)
	}
	var wg sync.WaitGroup
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue // another server is writing it
		}
		wg.Go(func() {
			if err := endLeftover(filepath.Join(dir, e.Name())); err != nil {
				logger.Runner.Warn("an agent of a server that has died may still run", "record", e.Name(), "error", err)
			}
		})
	}
	wg.Wait()
}

func endLeftover(file string) error {
	raw, err := wholefile.Read(file)
	if err != nil {
		return err
	}
	r := Record{file: file}
	if err := json.Unmarshal(raw, &r, jsonopt.Read); err != nil {
		return errors.Join(err, os.Remove(file)) // it will not say more the next time
	}
	if r.Server.Runs() {
		return nil
	}
	return r.End()
}
