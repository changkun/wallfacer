// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package ical reads calendars in the format that all of them can write, iCalendar
// (RFC 5545), from the address at which a service offers one.
//
// The files are written by the services, but much of what is in them was written by
// strangers, whose invitations are in a calendar as soon as they were sent. So a file
// may hold anything, and must neither stop wallfacer nor keep it busy.
package ical

import (
	"bytes"
	"errors"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/calendar"
)

// errNotCalendar means that a file is something else, such as a page to sign in on.
var errNotCalendar = &calendar.Error{Code: calendar.NotACalendar, Err: errors.New("ical: the file does not begin with a calendar")}

// errCutOff means that the end of a file is missing. Events could be too.
var errCutOff = &calendar.Error{Code: calendar.NotACalendar, Err: errors.New("ical: the end of the file is missing")}

// A File is the calendar of one iCalendar file.
type File struct {
	Name  string // empty when the file has none
	Color string // as in "#0b8043", or empty
	// Owner is the email address of the person whose calendar it is, or empty. Most
	// files do not say it. Without it nobody knows which answer is theirs.
	Owner string

	entries []*entry
}

// Parse reads a file.
func Parse(data []byte) (*File, error) {
	root, err := parseComponents(data)
	if err != nil {
		return nil, err
	}
	f := &File{Name: root.text("X-WR-CALNAME"), Color: hexColor(root.value("X-APPLE-CALENDAR-COLOR"))}
	if f.Name == "" {
		f.Name = root.text("NAME") // RFC 7986
	}
	if at := strings.IndexByte(f.Name, '@'); at > 0 && !strings.ContainsAny(f.Name, " <>") {
		f.Owner = f.Name // Google names the main calendar of a person by their address
	}
	zones := newZones(root)
	for _, c := range root.children {
		if c.name != "VEVENT" {
			continue
		}
		if e, ok := newEntry(c, zones); ok {
			f.entries = append(f.entries, e)
		}
	}
	return f, nil
}

// hexColor returns the color without its fourth part, which says how much of it is
// seen through.
func hexColor(s string) string {
	if len(s) != len("#rrggbb") && len(s) != len("#rrggbbaa") || s[0] != '#' || strings.Trim(s[1:], "0123456789abcdefABCDEF") != "" {
		return ""
	}
	return strings.ToLower(s[:len("#rrggbb")])
}

// component is one part of a file, from its BEGIN to its END.
type component struct {
	name       string
	properties []property
	children   []*component
}

type property struct {
	name   string
	params map[string]string // by name; of several values the first
	value  string
}

// read has the components of which something is used. The others can be large, such as
// the tasks of a person or the picture of an alarm.
var read = map[string]bool{"VCALENDAR": true, "VEVENT": true, "VTIMEZONE": true, "STANDARD": true, "DAYLIGHT": true}

// used has their properties.
var used = map[string]bool{
	"X-WR-CALNAME": true, "NAME": true, "X-APPLE-CALENDAR-COLOR": true, "X-WR-TIMEZONE": true,
	"TZID": true, "TZOFFSETFROM": true, "TZOFFSETTO": true,
	"UID": true, "SEQUENCE": true, "STATUS": true, "RECURRENCE-ID": true,
	"DTSTART": true, "DTEND": true, "DURATION": true, "RRULE": true, "RDATE": true, "EXDATE": true, "X-MICROSOFT-CDO-ALLDAYEVENT": true,
	"SUMMARY": true, "LOCATION": true, "DESCRIPTION": true, "URL": true, "ATTENDEE": true, "ORGANIZER": true,
	"CONFERENCE": true, "X-GOOGLE-CONFERENCE": true, "X-MICROSOFT-SKYPETEAMSMEETINGURL": true,
}

// parseComponents returns the first calendar of a file.
func parseComponents(data []byte) (*component, error) {
	var root *component
	var open []*component
	for line := range contentLines(data) {
		p, ok := parseProperty(line)
		if !ok {
			if root == nil {
				return nil, errNotCalendar
			}
			continue
		}
		switch p.name {
		case "BEGIN":
			c := &component{name: strings.ToUpper(strings.TrimSpace(p.value))}
			if root == nil {
				if c.name != "VCALENDAR" {
					return nil, errNotCalendar
				}
				root = c
			} else if parent := open[len(open)-1]; read[c.name] {
				parent.children = append(parent.children, c)
			}
			open = append(open, c)
		case "END":
			if len(open) == 0 {
				return nil, errNotCalendar
			}
			if open = open[:len(open)-1]; len(open) == 0 {
				return root, nil
			}
		default:
			if len(open) == 0 {
				return nil, errNotCalendar
			}
			if c := open[len(open)-1]; read[c.name] && used[p.name] {
				c.properties = append(c.properties, p)
			}
		}
	}
	if root == nil {
		return nil, errNotCalendar
	}
	return nil, errCutOff
}

// contentLines yields the lines of a file without those that are empty. A line that
// begins with a space goes on with the one before it, also in the middle of a letter
// that takes several bytes.
func contentLines(data []byte) func(yield func([]byte) bool) {
	return func(yield func([]byte) bool) {
		data = bytes.TrimPrefix(data, []byte("\ufeff"))
		var line []byte
		for len(data) > 0 {
			next, rest, _ := bytes.Cut(data, []byte("\n"))
			data = rest
			next = bytes.TrimSuffix(next, []byte("\r"))
			if len(next) > 0 && (next[0] == ' ' || next[0] == '\t') {
				line = append(line, next[1:]...)
				continue
			}
			if len(line) > 0 && !yield(line) {
				return
			}
			line = append([]byte(nil), next...)
		}
		if len(line) > 0 {
			yield(line)
		}
	}
}

// parseProperty reads a line such as `DTSTART;TZID="Europe/Berlin":20261225T090000`.
func parseProperty(line []byte) (property, bool) {
	s := strings.ToValidUTF8(string(line), "\ufffd")
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return property{}, false
	}
	p := property{name: strings.ToUpper(s[:end])}
	for s = s[end:]; s[0] == ';'; {
		name, rest, found := strings.Cut(s[1:], "=")
		if !found {
			return property{}, false
		}
		value, rest, ok := parameterValue(rest)
		if !ok {
			return property{}, false
		}
		if p.params == nil {
			p.params = map[string]string{}
		}
		p.params[strings.ToUpper(name)] = value
		s = rest
	}
	p.value = s[1:]
	return p, true
}

// parameterValue returns the first value of a parameter, and what follows all of
// them. That begins with the ";" of the next one or the ":" of the property's value.
func parameterValue(s string) (value, rest string, ok bool) {
	quoted := false
	first := -1
	for i := range len(s) {
		switch s[i] {
		case '"':
			quoted = !quoted
		case ',', ';', ':':
			if quoted {
				continue
			}
			if first < 0 {
				first = i
			}
			if s[i] != ',' {
				return withoutCarets.Replace(strings.Trim(s[:first], `"`)), s[i:], true
			}
		}
	}
	return "", "", false
}

// withoutCarets undoes the escapes of parameters (RFC 6868).
var withoutCarets = strings.NewReplacer("^n", "\n", "^'", `"`, "^^", "^")

// withoutEscapes undoes the escapes of texts.
var withoutEscapes = strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)

func (p property) text() string { return strings.TrimSpace(withoutEscapes.Replace(p.value)) }

// all yields the properties of a name.
func (c *component) all(name string) func(yield func(property) bool) {
	return func(yield func(property) bool) {
		for _, p := range c.properties {
			if p.name == name && !yield(p) {
				return
			}
		}
	}
}

func (c *component) property(name string) (property, bool) {
	i := slices.IndexFunc(c.properties, func(p property) bool { return p.name == name })
	if i < 0 {
		return property{}, false
	}
	return c.properties[i], true
}

func (c *component) value(name string) string {
	p, _ := c.property(name)
	return strings.TrimSpace(p.value)
}

func (c *component) text(name string) string {
	p, _ := c.property(name)
	return p.text()
}
