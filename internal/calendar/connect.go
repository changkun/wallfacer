// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
)

// connecting is an account for which the person is being asked.
type connecting struct {
	Connecting
	cancel context.CancelFunc
	done   chan struct{}
}

// Connecting is an account that the person is about to connect.
//
//ts:export CalendarConnecting
type Connecting struct {
	Kind Kind `json:"kind"`
	// Account is the ID of the account whose events the person wants to change, and absent
	// for one that they connect.
	Account string `json:"account,omitempty"`
	// Page is where the person allows it, when that is a page.
	Page string `json:"page,omitempty"`
	// Problem is why it did not work. It stays until the next try or [Accounts.Cancel].
	Problem ProblemCode `json:"problem,omitempty"`
}

// Connecting returns the account that is being connected, or nil.
func (a *Accounts) Connecting() *Connecting {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.connecting == nil {
		return nil
	}
	now := a.connecting.Connecting
	return &now
}

// Connect has the person asked to allow it, in place of what they were asked before. It
// returns once they are asked, and goes on until they have answered, which Connecting
// and State then show. An account that is connected already gets a new connection.
func (a *Accounts) Connect(ctx context.Context, kind Kind) error {
	// Google does not say which account it will be. When the person allowed changes in one
	// of them, a new connection to it must not take that away.
	return a.ask(ctx, Connecting{Kind: kind}, Want{Changes: a.changes(kind)})
}

// Allow has the person asked whether the events of an account can be changed too, as
// Connect does for a new one. When they say no, the connection that there is goes on.
func (a *Accounts) Allow(ctx context.Context, id string) error {
	s, err := a.find(id)
	if err != nil {
		return err
	}
	return a.ask(ctx, Connecting{Kind: s.Kind, Account: s.ID}, Want{Changes: true, Of: s.Of})
}

// changes reports whether the person allowed changes in an account of a kind.
func (a *Accounts) changes(kind Kind) bool {
	saved, err := a.list.view()
	return err == nil && slices.ContainsFunc(saved, func(s savedAccount) bool {
		return s.Kind == kind && slices.ContainsFunc(a.reader(s).content().Calendars, func(c Calendar) bool { return c.Writable })
	})
}

func (a *Accounts) ask(ctx context.Context, about Connecting, want Want) error {
	access, ok := a.kinds[about.Kind]
	if !ok || access.Ask == nil {
		return ErrNoSuchKind
	}
	a.Cancel()
	asking, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c := &connecting{Connecting: about, cancel: cancel, done: make(chan struct{})}
	asked := make(chan struct{})
	tellAsked := sync.OnceFunc(func() { close(asked) })
	started := a.start(c, func() {
		defer cancel()
		secret, err := access.Ask(asking, want, func(page string) {
			a.mu.Lock()
			c.Page = page
			a.mu.Unlock()
			tellAsked()
		})
		if err == nil {
			err = a.allowed(asking, about, secret)
		}
		a.finish(c, err)
	})
	if !started {
		cancel()
		return context.Canceled
	}
	select {
	case <-asked:
	case <-c.done:
	case <-ctx.Done():
	}
	a.tell()
	return ctx.Err()
}

// start runs do in the background, unless Run has ended or another one is asked.
func (a *Accounts) start(c *connecting, do func()) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ended || a.connecting != nil {
		return false
	}
	a.connecting = c
	a.running.Go(do)
	return true
}

func (a *Accounts) finish(c *connecting, err error) {
	a.mu.Lock()
	switch {
	case a.connecting != c: // It was given up.
		err = nil
	case err == nil:
		a.connecting = nil
	default:
		c.Page, c.Problem = "", CodeOf(err)
	}
	a.mu.Unlock()
	close(c.done)
	if err != nil {
		logger.Main.Warn("calendar: an account was not connected", "kind", c.Kind, "error", err)
	}
	a.tell()
}

// Cancel gives up what is being connected, or forgets why it did not work.
func (a *Accounts) Cancel() {
	a.mu.Lock()
	c := a.connecting
	a.connecting = nil
	a.mu.Unlock()
	if c == nil {
		return
	}
	c.cancel()
	<-c.done
	a.tell()
}

// held is a secret that is only in memory, until it is known that it can be used.
type held string

func (h *held) Load() (string, error) { return string(*h), nil }
func (h *held) Save(v string) error   { *h = held(v); return nil }
func (h *held) Delete() error         { *h = ""; return nil }

// Add connects an account whose secret the person has. It is read first, and not added
// when that fails: most often the secret is another one then, or not complete. of says
// what the secret is for without giving it away. The name can be empty.
func (a *Accounts) Add(ctx context.Context, kind Kind, secret, of, name string) error {
	access, ok := a.kinds[kind]
	if !ok {
		return ErrNoSuchKind
	}
	a.adding.Lock()
	defer a.adding.Unlock()
	saved, err := a.list.view()
	if err != nil {
		return err
	}
	for _, s := range saved {
		if s.Kind != kind {
			continue
		}
		if other, err := a.secrets(secretName(s.ID)).Load(); err == nil && other == secret {
			return ErrConnected
		}
	}
	mine := held(secret)
	source := access.Open(&mine)
	calendars, err := source.Calendars(ctx)
	if err != nil {
		return err
	}
	if len(calendars) > 0 {
		name = cmp.Or(name, calendars[0].Name)
	}
	return a.put(ctx, source, &mine, savedAccount{ID: uuid.NewString(), Kind: kind, Name: cmp.Or(oneLine(name), of), Of: of})
}

// allowed adds the account that the person has allowed, or renews it.
func (a *Accounts) allowed(ctx context.Context, about Connecting, secret string) error {
	a.adding.Lock()
	defer a.adding.Unlock()
	kind := about.Kind
	mine := held(secret)
	source := a.kinds[kind].Open(&mine)
	calendars, err := source.Calendars(ctx)
	if err != nil {
		return err
	}
	if about.Account != "" && !slices.ContainsFunc(calendars, func(c Calendar) bool { return c.Writable }) {
		return &Error{Code: Denied, Err: errors.New("calendar: the person did not allow changes")}
	}
	s := savedAccount{ID: uuid.NewString(), Kind: kind, Name: "Calendar of this Mac"}
	if kind != KindMac { // which has the calendars of many accounts
		if i := slices.IndexFunc(calendars, func(c Calendar) bool { return c.Account != "" }); i >= 0 {
			s.Of = calendars[i].Account
		}
		s.Name = cmp.Or(s.Of, "Google")
	}
	saved, err := a.list.view()
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(saved, func(old savedAccount) bool { return old.Kind == kind && old.Of == s.Of }); i >= 0 {
		s = saved[i]
	}
	return a.put(ctx, source, &mine, s)
}

// put reads the account and saves it, in place of one with its ID. The caller holds
// adding.
func (a *Accounts) put(ctx context.Context, source Source, secret *held, s savedAccount) error {
	first, err := read(ctx, source, s, content{}, schedule.Clock{}.Now())
	if err != nil {
		return err
	}
	a.retire(s)
	// What it has now, as the source can have renewed it.
	kept := a.secrets(secretName(s.ID))
	if err := kept.Save(string(*secret)); err != nil {
		return &Error{Code: NotKept, Err: fmt.Errorf("calendar: keep the secret of the account: %w", err)}
	}
	r := a.reader(s)
	if err := r.keep(first); err != nil {
		return err
	}
	err = a.list.change(func(saved []savedAccount) ([]savedAccount, error) {
		if slices.ContainsFunc(saved, func(old savedAccount) bool { return old.ID == s.ID }) {
			return saved, nil
		}
		return append(slices.Clone(saved), s), nil
	})
	if err != nil {
		a.retire(s)
		r.forget()
		return errors.Join(err, kept.Delete())
	}
	a.tell()
	return nil
}
