// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
)

// An attempt is the joining of an organization that goes on, of which there is one at a time.
type attempt struct {
	mu     sync.Mutex
	now    *joiningNow // nil when there is none
	cancel context.CancelFunc
}

// joiningNow is how far this computer is in joining an organization.
//
//ts:export JoiningNow
type joiningNow struct {
	Server string `json:"server"`
	Code   string `json:"code"` // that the page has to show as well
	Page   string `json:"page"` // where a person confirms it
	// Exposed is whether others on the network can read what goes to the server.
	Exposed bool      `json:"exposed"`
	Until   time.Time `json:"until"`
	// Failure says why it is over without having joined, and is empty before.
	Failure string `json:"failure"`
}

// state returns the attempt, or nil when there is none.
func (a *attempt) state() *joiningNow {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now == nil {
		return nil
	}
	return new(*a.now)
}

// begin replaces the attempt by another one, and returns when that ends.
func (a *attempt) begin(ctx context.Context, now joiningNow) (_ context.Context, end func(failure string)) {
	ctx, cancel := context.WithCancel(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
	mine := &now
	a.now, a.cancel = mine, cancel
	return ctx, func(failure string) {
		cancel()
		a.mu.Lock()
		defer a.mu.Unlock()
		switch {
		case a.now != mine: // another one has begun, or the person has given up
		case failure == "":
			a.now = nil
		default:
			a.now = new(now)
			a.now.Failure = failure
		}
	}
}

// giveUp ends the attempt, or forgets why it failed.
func (a *attempt) giveUp() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
	a.now, a.cancel = nil, nil
}

// ask asks a server for a code under which this computer can join, and has it join once a
// person has confirmed the code there.
//
//nolint:contextcheck // the person confirms after the request has been answered
func (o *organizations) ask(ctx context.Context, server client.Server) error {
	offer, err := server.Ask(ctx, client.ComputerName())
	if err != nil {
		return err
	}
	within, end := o.attempt.begin(o.links.ctx, joiningNow{
		Server: string(server), Code: offer.Code, Page: offer.Address, Exposed: joining.Exposed(string(server)),
		Until: time.Now().Add(time.Duration(offer.Seconds) * time.Second),
	})
	o.links.loop(func() { end(o.finish(within, server, offer)) })
	return nil
}

// finish waits for the person, and returns what to tell them when this computer has not
// joined.
func (o *organizations) finish(ctx context.Context, server client.Server, offer joining.Offer) (failure string) {
	_, err := o.kept.Finish(ctx, server, offer)
	untold, isUntold := errors.AsType[*client.Untold](err)
	refusal, isRefusal := errors.AsType[*client.Refusal](err)
	switch {
	case isUntold: // that this computer was there before, which harms nobody
		logger.Main.InfoContext(ctx, "a server still names this computer twice", "server", untold.Server, "error", untold.Err)
	case errors.Is(err, client.ErrLate):
		return "Nobody confirmed the code in time."
	case isRefusal:
		return refusal.Message
	case ctx.Err() != nil: // the person has given up, or this program ends
		return ""
	case err != nil:
		logger.Main.WarnContext(ctx, "this computer has not joined an organization", "server", server, "error", err)
		return "This computer could not join. The log says why."
	}
	o.look(ctx)
	return ""
}

// leave has this computer leave an organization, and reports whether its server knows it.
func (o *organizations) leave(ctx context.Context, m client.Membership) (told bool, err error) {
	err = o.kept.Leave(ctx, m)
	untold, isUntold := errors.AsType[*client.Untold](err)
	if err != nil && !isUntold {
		return false, err
	}
	if isUntold {
		logger.Main.InfoContext(ctx, "a server does not know that this computer has left", "server", untold.Server, "error", untold.Err)
	}
	o.look(ctx)
	return !isUntold, nil
}
