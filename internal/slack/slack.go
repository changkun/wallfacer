// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package slack sends notices to one place in Slack, over the address of an incoming
// webhook. The person makes that address with an app of their own, which can do nothing
// else.
package slack

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Services are the servers of Slack: that of everybody, and that of the authorities of the
// United States.
var Services = []string{"https://hooks.slack.com", "https://hooks.slack-gov.com"}

// What can go wrong with a connection.
var (
	// ErrAddress means that an address is not one of Slack that takes messages.
	ErrAddress = errors.New("slack: this is not the address of a webhook")
	// ErrEnded means that Slack takes nothing at the address, or no longer does.
	ErrEnded = errors.New("slack: nothing is taken at the address")
	// ErrNotRead means that what was kept of the connection cannot be read.
	ErrNotRead = errors.New("slack: the connection cannot be read")
	// ErrNotKept means that a connection cannot be kept.
	ErrNotKept = errors.New("slack: the connection cannot be kept")
)

// Keeper is where the connection survives a restart.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}

// A Connection sends to the place that the person has chosen in Slack.
type Connection struct {
	services []string
	keep     Keeper

	mu    sync.Mutex
	place *place // nil when there is none; valid once read is set
	read  bool
}

// place is kept as JSON.
type place struct {
	Address string `json:"address"` // a secret: whoever has it can write there
	Ended   bool   `json:"ended,omitzero"`
}

// NewConnection returns the connection that keep holds. services are [Services], or what
// stands in for them in a test.
func NewConnection(services []string, keep Keeper) *Connection {
	return &Connection{services: services, keep: keep}
}

// Status is what the settings show about the connection. The address is not in it.
//
//ts:export SlackConnection
type Status struct {
	Connected bool `json:"connected"`
	// Ended is true when Slack no longer takes what is sent.
	Ended bool `json:"ended"`
}

// Status returns the state of the connection, without a question to Slack.
func (c *Connection) Status() (Status, error) {
	p, err := c.load()
	if err != nil || p == nil {
		return Status{}, err
	}
	return Status{Connected: true, Ended: p.Ended}, nil
}

// Connect sends a first message to an address and keeps it. The one before stays when
// Slack does not take the message.
func (c *Connection) Connect(ctx context.Context, address string) (Status, error) {
	if !c.isOfSlack(address) {
		return Status{}, ErrAddress
	}
	hello := message([]notice.Notice{{Title: "Wallfacer is connected", Text: "What needs you while you are away comes here."}}, nil)
	if err := post(ctx, address, hello); err != nil {
		return Status{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.set(&place{Address: address}); err != nil {
		return Status{}, err
	}
	return Status{Connected: true}, nil
}

// isOfSlack keeps everything that is sent from going elsewhere, whatever is entered.
func (c *Connection) isOfSlack(address string) bool {
	u, err := url.Parse(address)
	return err == nil && slices.Contains(c.services, u.Scheme+"://"+u.Host) && u.User == nil &&
		strings.HasPrefix(u.Path, "/services/") && u.RawQuery == "" && u.Fragment == ""
}

// Disconnect deletes the address on this computer. Slack forgets it only when the person
// removes the app there.
func (c *Connection) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.keep.Delete(); err != nil {
		return fmt.Errorf("delete the connection to Slack: %w", err)
	}
	c.place, c.read = nil, true
	return nil
}

// Send sends notices as one message, each with the link that link returns for it, unless
// that is empty. Its errors are those of a [notice.Messenger], and [ErrEnded] once, when
// Slack no longer takes messages.
func (c *Connection) Send(ctx context.Context, notices []notice.Notice, link func(notice.Notice) string) error {
	p, err := c.load()
	if err != nil {
		return err
	}
	if p == nil || p.Ended {
		return notice.ErrNowhere
	}
	err = post(ctx, p.Address, message(notices, link))
	if errors.Is(err, ErrEnded) {
		c.end(p)
	}
	return err
}

// load returns the place, or nil.
func (c *Connection) load() (*place, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.read {
		return c.place, nil
	}
	value, err := c.keep.Load()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotRead, err)
	}
	if value != "" {
		var p place
		if err := json.Unmarshal([]byte(value), &p, jsonopt.Read); err != nil {
			return nil, fmt.Errorf("%w: what is kept is not in the expected form", ErrNotRead) // the error can quote the address
		}
		c.place = &p
	}
	c.read = true
	return c.place, nil
}

// set keeps p. The caller holds mu.
func (c *Connection) set(p *place) error {
	value, err := json.Marshal(p, jsonopt.Write)
	if err == nil {
		err = c.keep.Save(string(value))
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotKept, err)
	}
	c.place, c.read = p, true
	return nil
}

// end notes that Slack takes nothing at the address of p, unless there is another by now.
func (c *Connection) end(p *place) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.place != p {
		return
	}
	ended := &place{Address: p.Address, Ended: true}
	if err := c.set(ended); err != nil {
		// Slack says so again after a restart.
		logger.Main.Warn("that the connection to Slack has ended could not be kept", "error", err)
		c.place = ended
	}
}
