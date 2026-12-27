// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package linear is Linear as a place where people keep what there is to do. It asks as one
// person, with a key that they have made there.
package linear

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// API is the address of Linear that everybody uses. There is no other.
const API = "https://api.linear.app/graphql"

// What can go wrong on this computer.
var (
	// ErrNotRead means that what was kept of the connection cannot be read.
	ErrNotRead = errors.New("linear: the connection cannot be read")
	// ErrNotKept means that a connection cannot be kept.
	ErrNotKept = errors.New("linear: the connection cannot be kept")
)

// Keeper is where the connection survives a restart.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}

// A Connection is the connection of one person to Linear. Its errors are of the kinds of
// [issues], where [issues.ErrEnded] is a key that Linear does not accept.
type Connection struct {
	api  string
	keep Keeper

	mu     sync.Mutex
	person *person // nil when there is none; valid once read is set
	read   bool
	// again is when Linear takes requests again after there were too many.
	again time.Time
}

// person is whose key it is. It is kept as JSON.
type person struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Workspace is how the addresses of their issues begin.
	Workspace string `json:"workspace"`
	// Ended is set when Linear no longer accepts the key. The name stays, to say whose
	// connection it was.
	Ended bool `json:"ended,omitzero"`
}

// NewConnection returns the connection that keep holds. api is [API], or what stands in for
// it in a test.
func NewConnection(api string, keep Keeper) *Connection {
	return &Connection{api: api, keep: keep}
}

// Status is what the settings show about the connection. The key is not in it.
//
//ts:export LinearConnection
type Status struct {
	Connected bool `json:"connected"`
	// Name is whose key it is.
	Name string `json:"name"`
	// Ended is true when Linear no longer accepts the key.
	Ended bool `json:"ended"`
}

// Status returns the state of the connection, without a question to Linear.
func (c *Connection) Status() (Status, error) {
	who, err := c.load()
	if err != nil || who == nil {
		return Status{}, err
	}
	return Status{Connected: true, Name: who.Name, Ended: who.Ended}, nil
}

// Connect asks Linear whose key it is and keeps it. The one before stays when Linear does
// not accept this one.
func (c *Connection) Connect(ctx context.Context, key string) (Status, error) {
	var answer struct {
		Viewer struct {
			Name         string `json:"name"`
			Organization struct {
				URLKey string `json:"urlKey"`
			} `json:"organization"`
		} `json:"viewer"`
	}
	if strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return Status{}, fmt.Errorf("the key has signs that no key has: %w", issues.ErrEnded)
	}
	if err := c.request(ctx, key, `query { viewer { name organization { urlKey } } }`, nil, &answer); err != nil {
		return Status{}, fmt.Errorf("ask whose key it is: %w", err)
	}
	who := person{Key: key, Name: answer.Viewer.Name, Workspace: answer.Viewer.Organization.URLKey}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.set(&who); err != nil {
		return Status{}, err
	}
	c.again = time.Time{}
	return Status{Connected: true, Name: who.Name}, nil
}

// Disconnect deletes the key on this computer. Linear forgets it only on its own page.
func (c *Connection) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.keep.Delete(); err != nil {
		return fmt.Errorf("delete the connection to Linear: %w", err)
	}
	c.person, c.read = nil, true
	return nil
}

// load returns whose key there is, or nil.
func (c *Connection) load() (*person, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.read {
		return c.person, nil
	}
	value, err := c.keep.Load()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotRead, err)
	}
	if value != "" {
		var who person
		if err := json.Unmarshal([]byte(value), &who, jsonopt.Read); err != nil {
			return nil, fmt.Errorf("%w: what is kept is not in the expected form", ErrNotRead) // the error can quote the key
		}
		c.person = &who
	}
	c.read = true
	return c.person, nil
}

// set keeps who. The caller holds mu.
func (c *Connection) set(who *person) error {
	value, err := json.Marshal(who, jsonopt.Write)
	if err == nil {
		err = c.keep.Save(string(value))
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotKept, err)
	}
	c.person, c.read = who, true
	return nil
}

// ask asks Linear as the connected person.
func (c *Connection) ask(ctx context.Context, query string, vars map[string]any, out any) error {
	who, err := c.load()
	switch {
	case err != nil:
		return err
	case who == nil:
		return issues.ErrNotConnected
	case who.Ended:
		return issues.ErrEnded
	case c.limited():
		return issues.ErrLimited
	}
	err = c.request(ctx, who.Key, query, vars, out)
	if errors.Is(err, issues.ErrEnded) {
		c.end(who)
	}
	return err
}

// limited reports whether Linear still wants no requests.
func (c *Connection) limited() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.again)
}

// end notes that Linear no longer accepts the key of who, unless there is another by now.
func (c *Connection) end(who *person) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.person != who {
		return
	}
	ended := *who
	ended.Ended = true
	if err := c.set(&ended); err != nil {
		// Linear says so again after a restart.
		logger.Main.Warn("that the connection to Linear has ended could not be kept", "error", err)
		c.person = &ended
	}
}
