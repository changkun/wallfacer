// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"
)

const (
	maxLine   = 500 // characters of a title or a place
	maxPeople = 200
)

// Clean returns those of the events that take place between from and to, in the order
// in which they begin. Each is as it is shown and kept: with plain text, the address of
// its call, people only, and nothing that a stranger could do harm with. Every source
// passes what it has read through it.
func Clean(events []Event, from, to time.Time) []Event {
	events = slices.DeleteFunc(events, func(e Event) bool { return !e.overlaps(from, to) })
	for i, e := range events {
		events[i] = clean(e)
	}
	sortEvents(events)
	return events
}

func clean(e Event) Event {
	e.Title, e.Place, e.Text = oneLine(e.Title), oneLine(e.Place), PlainText(e.Text)
	if !isWeb(e.Call, "https") {
		e.Call = FindCall(e.Place, e.Text)
	}
	// It becomes a link in the console, where javascript: would run.
	if !isWeb(e.Link, "https", "http") {
		e.Link = ""
	}
	// The occurrences of a series share the list.
	e.People = slices.DeleteFunc(slices.Clone(e.People), func(p Person) bool { return isGroupOrRoom(p.Email) })
	if len(e.People) > maxPeople {
		if me := slices.IndexFunc(e.People, func(p Person) bool { return p.Me }); me >= maxPeople {
			e.People[maxPeople-1] = e.People[me]
		}
		e.People = e.People[:maxPeople] // utf8-safe: a list of people
	}
	return e
}

func oneLine(s string) string { return sanitize.Truncate(inOneLine(s), maxLine) }

func inOneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func isWeb(address string, schemes ...string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Host != "" && slices.Contains(schemes, u.Scheme)
}

// isGroupOrRoom finds the addresses that Google gives to calendars of groups and to
// rooms, which take part in events as if they were people.
func isGroupOrRoom(email string) bool {
	return strings.HasSuffix(email, "@group.calendar.google.com") || strings.HasSuffix(email, "@resource.calendar.google.com")
}

// Declined reports whether the person whose calendar it is said that they do not come.
func (e Event) Declined() bool {
	return slices.ContainsFunc(e.People, func(p Person) bool { return p.Me && p.Answer == Declined })
}

// WithHost returns the people of an event with the one who invited them, who often is
// not in the list of a service. The event of one person has none.
func WithHost(host Person, invited []Person) []Person {
	if len(invited) == 0 || host == (Person{}) || slices.ContainsFunc(invited, func(p Person) bool {
		// Without an address, as in iCloud, the name is all there is to know them by.
		return strings.EqualFold(p.Email, host.Email) && (p.Email != "" || p.Name == host.Name)
	}) {
		return invited
	}
	host.Answer = Accepted
	return append([]Person{host}, invited...)
}
