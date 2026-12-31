// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/store"
)

// An error in production is in the Inbox as long as it waits, see [Board.needsOfShipping]. It is
// an event as well when an agent is to read it.

// readsErrors reports whether new errors in production are events.
func (b *Board) readsErrors() bool {
	errors := b.inboxNow().Errors
	return errors.Takes.Reads()
}

// hasErrors reports whether agents can read errors in the workspace. On a board that a team
// shares, each computer would have the same error read.
func (b *Board) hasErrors(ctx context.Context) bool {
	return b.desk.Load() == nil && len(b.sourcesOfErrors(ctx)) > 0
}

// takeErrors makes an event of each error that is new, the oldest first, as many as agents may
// read today, and takes away those that nobody has to decide about any more. The others are in
// the Inbox as they are.
func (b *Board) takeErrors(ctx context.Context, states []production.State) {
	if !b.readsErrors() || !b.hasErrors(ctx) || b.breakers["errors"].isOpen() {
		return
	}
	if refused := b.eventsFromErrors(ctx, states); refused != nil {
		logger.Handler.WarnContext(ctx, "no agent reads the errors in production", "workspace", b.id, "error", refused.cause)
		b.breakers["errors"].recordFailure(refused.failure.Message())
		return
	}
	b.breakers["errors"].recordSuccess()
}

func (b *Board) eventsFromErrors(ctx context.Context, states []production.State) *refusal {
	stored := func(err error) *refusal { return &refusal{failure: failEventNotSaved, cause: err} }
	had, err := b.everDecided(ctx)
	if err != nil {
		return stored(err)
	}
	fresh := newErrors(states, b.inboxNow().Errors.Since)
	if err := b.book.Drop(func(e automation.Event) bool { return isOver(e, states, fresh, had) }); err != nil {
		return stored(err)
	}
	events, err := b.book.Events()
	if err != nil {
		return stored(err)
	}
	read, err := b.book.ReadSince(store.AboutError, time.Now().Add(-automation.Day))
	if err != nil {
		return stored(err)
	}
	room := mostRead[store.AboutError] - read
	for _, e := range events {
		if e.About.Kind == store.AboutError && !e.IsRead() {
			room--
		}
	}
	for _, n := range fresh {
		name := automation.NameOf(aboutError(n))
		if _, waits := events[name]; waits || had[name] {
			continue
		}
		if room <= 0 {
			return nil
		}
		if refused := b.eventFromError(ctx, n); refused != nil {
			return refused
		}
		room--
	}
	return nil
}

// newErrors returns the errors that began after a time, the oldest first.
func newErrors(states []production.State, since time.Time) []production.News {
	fresh := slices.DeleteFunc(production.NewIn(states), func(n production.News) bool {
		return n.Source.Kind == production.Address || !n.First.After(since)
	})
	slices.SortStableFunc(fresh, func(a, b production.News) int { return a.First.Compare(b.First) })
	return fresh
}

// isOver reports whether an event of an error needs no decision any more: it has a task, was put
// aside, or its source does not have it any more. A source that does not answer says nothing.
func isOver(e automation.Event, states []production.State, fresh []production.News, had map[string]bool) bool {
	if e.About.Kind != store.AboutError {
		return false
	}
	if had[automation.NameOf(e.About)] {
		return true
	}
	silent := slices.ContainsFunc(states, func(s production.State) bool { return s.Source.ID == e.About.Source && s.Err != nil })
	return !silent && !slices.ContainsFunc(fresh, func(n production.News) bool { return n.Source.ID == e.About.Source && n.ID == e.About.ID })
}

func aboutError(n production.News) store.About {
	about := store.About{Kind: store.AboutError, Source: n.Source.ID, ID: n.ID, Title: n.Title}
	if production.IsWebPage(n.URL) {
		about.URL = n.URL
	}
	return about
}

func (b *Board) eventFromError(ctx context.Context, n production.News) *refusal {
	details, err := b.lookInto(ctx, nil, n.Source.ID, n.ID)
	if err != nil {
		return productionRefusal(err)
	}
	about := aboutError(n)
	if refused := checkAbout(&about); refused != nil {
		return refused
	}
	if err := b.book.Put(automation.Event{About: about, Prompt: details.Prompt, At: time.Now()}); err != nil {
		return &refusal{failure: failEventNotSaved, cause: err}
	}
	b.arrived.Ring()
	return nil
}
