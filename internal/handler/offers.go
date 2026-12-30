// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/builtin"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
)

const (
	// offersHold is how long the list of models of an account is used without a new question.
	offersHold = 10 * time.Minute
	// offersAgain is how long it takes to the next question when there was no answer.
	offersAgain = time.Minute
	// offersWait is how long a page waits for a list that nobody has yet.
	offersWait = 2 * time.Second
)

// offers has the models that a key may use at an address with those of many makers. The
// address is asked, because only it knows them.
type offers struct {
	ask func(ctx context.Context, address, key string) ([]string, error)

	mu    sync.Mutex
	of    accountAccess
	names []string
	since time.Time
	asks  chan struct{} // closed when the question under way has its answer; nil without one
}

// find returns the models for what the settings have. The first list for a key is waited for,
// though not for long. Later ones are asked for while the last one is shown.
func (o *offers) find(now accountAccess) []string {
	if now.key == "" {
		return nil
	}
	o.mu.Lock()
	if o.of != now {
		o.of, o.names, o.since, o.asks = now, nil, time.Time{}, nil
	}
	if o.asks == nil && time.Since(o.since) > offersHold {
		answered := make(chan struct{})
		o.asks = answered
		go o.refresh(now, answered)
	}
	names, first, answered := o.names, o.since.IsZero(), o.asks
	o.mu.Unlock()
	if !first || answered == nil {
		return names
	}
	select {
	case <-answered:
	case <-time.After(offersWait):
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.of != now {
		return nil
	}
	return o.names
}

func (o *offers) refresh(of accountAccess, answered chan struct{}) {
	defer close(answered)
	ask := o.ask
	if ask == nil {
		ask = builtin.Offered
	}
	names, err := ask(context.Background(), of.address, of.key)
	if err != nil { // the test of the account says it to the person
		logger.Handler.Warn("an account does not say which models it has", "error", err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.of != of {
		return
	}
	o.asks, o.since = nil, time.Now()
	if err != nil {
		o.since = o.since.Add(offersAgain - offersHold)
		return
	}
	o.names = names
}

// offered returns the models of the accounts that list their own.
func (h *Handler) offered(settings envconfig.Config) map[account.ID][]string {
	access := h.accessTo(account.Latere, settings)
	door, _ := harness.DoorOf(string(account.Latere))
	access.address = cmp.Or(access.address, door.Usual)
	return map[account.ID][]string{account.Latere: h.offers.find(access)}
}
