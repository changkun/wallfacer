// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical

import (
	"cmp"

	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
)

// entry is one VEVENT: an event, a series, or one occurrence of a series that is
// different from the others.
type entry struct {
	uid       string
	version   int // of several with the same UID, the highest is valid
	cancelled bool

	start  moment
	length span

	rule    *rule
	more    []moment // times at which the series also is
	except  []moment // times at which it is not
	instead *moment  // the time of the series that this entry takes the place of

	event calendar.Event // what does not depend on the time
}

func (e *entry) repeats() bool { return e.rule != nil || len(e.more) > 0 }

// newEntry reads a VEVENT. It is false for one without a time.
func newEntry(c *component, zones *zones) (*entry, bool) {
	start, ok := c.moment("DTSTART", zones)
	if !ok {
		logger.Main.Debug("an event of a calendar file has no time that can be read")
		return nil, false
	}
	e := &entry{
		uid: c.value("UID"), cancelled: strings.EqualFold(c.value("STATUS"), "CANCELLED"), start: start,
		more: c.moments("RDATE", zones), except: c.moments("EXDATE", zones),
	}
	e.version, _ = strconv.Atoi(c.value("SEQUENCE")) // 0 for one that was never changed
	e.length = lengthOf(c, start, zones)
	// Exchange writes whole days as times from midnight to midnight.
	if strings.EqualFold(c.value("X-MICROSOFT-CDO-ALLDAYEVENT"), "TRUE") && !start.day && start.clock.Equal(midnight(start.clock)) {
		e.start = moment{clock: start.clock, day: true}
		e.length = span{days: max(1, int((e.length.exact+12*time.Hour)/(24*time.Hour)))}
	}
	if m, ok := c.moment("RECURRENCE-ID", zones); ok {
		e.instead = &m
	}
	if s := c.value("RRULE"); s != "" && e.instead == nil {
		if r, err := parseRule(s); err == nil {
			e.rule = &r
		} else {
			logger.Main.Debug("a series of a calendar file is shown once", "error", err)
		}
	}
	e.event = calendar.Event{
		UID: e.uid, AllDay: e.start.day, Title: c.text("SUMMARY"), Place: c.text("LOCATION"), Text: c.text("DESCRIPTION"),
		Call: callOf(c), Link: c.value("URL"), People: peopleOf(c),
	}
	return e, true
}

func midnight(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, t.Location())
}

func (c *component) moment(name string, zones *zones) (moment, bool) {
	p, ok := c.property(name)
	if !ok {
		return moment{}, false
	}
	return parseTime(p.value, zones.find(p.params["TZID"]))
}

func (c *component) moments(name string, zones *zones) []moment {
	var all []moment
	for p := range c.all(name) {
		for value := range strings.SplitSeq(p.value, ",") {
			// Of a period only the start is taken. It would have a length of its own.
			value, _, _ = strings.Cut(value, "/")
			if m, ok := parseTime(value, zones.find(p.params["TZID"])); ok {
				all = append(all, m)
			}
		}
	}
	return all
}

func lengthOf(c *component, start moment, zones *zones) span {
	if s, ok := parseSpan(c.value("DURATION")); ok {
		return s
	}
	end, ok := c.moment("DTEND", zones)
	switch {
	case start.day && ok:
		return span{days: max(1, int(end.clock.Sub(start.clock)/(24*time.Hour)))}
	case start.day:
		return span{days: 1}
	case !ok:
		return span{}
	}
	// A time without a zone is one of whoever reads it. The length is the same for all
	// of them when both are such times.
	utc := place{time.UTC}
	return span{exact: max(0, end.at(utc).Sub(start.at(utc)))}
}

// callOf returns the address of the call that a service wrote into a property of its
// own, or "".
func callOf(c *component) string {
	for p := range c.all("CONFERENCE") { // RFC 7986
		if strings.HasPrefix(p.value, "https:") {
			return p.value
		}
	}
	return cmp.Or(c.value("X-GOOGLE-CONFERENCE"), c.value("X-MICROSOFT-SKYPETEAMSMEETINGURL"))
}

// peopleOf returns those who were invited, with the one who did it. An event of one
// person has none.
func peopleOf(c *component) []calendar.Person {
	var people []calendar.Person
	for p := range c.all("ATTENDEE") {
		if kind := strings.ToUpper(p.params["CUTYPE"]); kind == "ROOM" || kind == "RESOURCE" {
			continue
		}
		person := personOf(p)
		switch strings.ToUpper(p.params["PARTSTAT"]) {
		case "ACCEPTED":
			person.Answer = calendar.Accepted
		case "DECLINED":
			person.Answer = calendar.Declined
		case "TENTATIVE":
			person.Answer = calendar.Tentative
		}
		people = append(people, person)
	}
	organizer, ok := c.property("ORGANIZER")
	if !ok || len(people) == 0 {
		return people
	}
	host := personOf(organizer)
	if slices.ContainsFunc(people, func(p calendar.Person) bool {
		// Without an address, as in iCloud, the name is all there is to know them by.
		return strings.EqualFold(p.Email, host.Email) && (p.Email != "" || p.Name == host.Name)
	}) {
		return people
	}
	host.Answer = calendar.Accepted
	return append([]calendar.Person{host}, people...)
}

func personOf(p property) calendar.Person {
	email := strings.TrimSpace(p.value)
	if len(email) >= len("mailto:") && strings.EqualFold(email[:len("mailto:")], "mailto:") {
		email = email[len("mailto:"):]
	} else {
		email = "" // Exchange and iCloud have other addresses for people without one
	}
	name := p.params["CN"]
	if strings.EqualFold(name, email) {
		name = ""
	}
	return calendar.Person{Name: name, Email: email}
}
