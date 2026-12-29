// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/wordplace"
	"latere.ai/x/wallfacer/internal/schedule"
)

const (
	// searchYears is how far back and ahead Search looks. Of a connected calendar there is
	// only what was read of it.
	searchYears = 1
	// mostFound is how many events Search returns at most.
	mostFound = 50
)

// Search returns the events that have every word of the query in their title, their place
// or the names and addresses of the others who take part: those that are not over in the
// order in which they begin, and then those that are, the latest first. Of a series it has
// the next one, or the last one when none is left. Without a query it is all of them.
//
// The events of a hidden calendar are not among them.
func (b *Book) Search(ctx context.Context, query string) ([]Event, error) {
	now := schedule.Clock{}.Now()
	_, events, _, err := b.Read(ctx, now.AddDate(-searchYears, 0, 0), now.AddDate(searchYears, 0, 0))
	if err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(query))
	over := func(e Event) bool { return e.End.Before(now) }
	coming, past := []Event{}, []Event{}
	for _, e := range events {
		switch {
		case !e.has(words):
		case over(e.Event):
			past = append(past, e.Event)
		default:
			coming = append(coming, e.Event)
		}
	}
	slices.SortStableFunc(past, func(a, b Event) int { return cmp.Compare(b.Start.Unix(), a.Start.Unix()) })
	found := oneOfEach(append(coming, past...))
	return found[:min(len(found), mostFound)], nil
}

// has reports whether an event has every one of the words, which are in lower case. The
// person whose calendar it is does not count, because they are in all of them.
func (e Event) has(words []string) bool {
	in := []string{e.Title, e.Place}
	for _, p := range e.People {
		if !p.Me {
			in = append(in, p.Name, p.Email)
		}
	}
	text := strings.ToLower(strings.Join(in, "\n"))
	return !slices.ContainsFunc(words, func(w string) bool { return wordplace.Index(text, w) < 0 })
}

// oneOfEach returns the first event of each series, and those that take place once.
func oneOfEach(events []Event) []Event {
	seen := map[[2]string]bool{}
	return slices.DeleteFunc(events, func(e Event) bool {
		series := [2]string{e.Calendar, e.UID}
		defer func() { seen[series] = true }()
		return seen[series]
	})
}
