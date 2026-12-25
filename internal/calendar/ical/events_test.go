// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package ical_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/ical"
)

func zone(t testing.TB, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func parse(t testing.TB, data string) *ical.File {
	t.Helper()
	f, err := ical.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// file returns a file with these events, as lines of iCalendar.
func file(events ...string) string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\n" + strings.Join(events, "\nEND:VEVENT\nBEGIN:VEVENT\n") + "\nEND:VEVENT\nEND:VCALENDAR\n"
}

// said writes an event as a line: when, what, and which occurrence it is.
func said(e calendar.Event) string {
	form := "Mon 02.01. 15:04"
	if e.AllDay {
		form = "Mon 02.01."
	}
	s := e.Start.Format(form) + " to " + e.End.Format(form) + ": " + e.Title
	if e.Occurrence != nil && !e.Occurrence.Equal(e.Start) {
		s += ", in place of " + e.Occurrence.Format(form)
	} else if e.Occurrence != nil {
		s += ", of a series"
	}
	return s
}

func wantEvents(t testing.TB, got []calendar.Event, want ...string) {
	t.Helper()
	var have []string
	for _, e := range got {
		have = append(have, said(e))
	}
	if !slices.Equal(have, want) {
		t.Errorf("got\n\t%s\nwant\n\t%s", strings.Join(have, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// The files are as the services write them. The clocks in Berlin go back on 25
// October 2026.
func TestEvents_OfTheServices(t *testing.T) {
	t.Parallel()
	berlin := zone(t, "Europe/Berlin")
	for _, c := range []struct {
		file        string
		from, to    time.Time
		name, color string
		want        []string
	}{
		{
			file: "google", name: "ana@example.com",
			from: time.Date(2026, 10, 15, 0, 0, 0, 0, berlin), to: time.Date(2026, 10, 30, 0, 0, 0, 0, berlin),
			want: []string{
				"Wed 14.10. to Sat 17.10.: Trade fair",
				"Thu 15.10. 09:00 to Thu 15.10. 09:15: Standup, of a series",
				"Thu 15.10. 14:00 to Thu 15.10. 15:00: Review of the quarter",
				"Thu 22.10. 14:00 to Thu 22.10. 14:30: Standup with guests, in place of Thu 22.10. 09:00",
				"Thu 29.10. 09:00 to Thu 29.10. 09:15: Standup, of a series",
			},
		},
		{
			file: "icloud", name: "Familie", color: "#ff2968",
			from: time.Date(2026, 10, 28, 0, 0, 0, 0, berlin), to: time.Date(2026, 12, 1, 0, 0, 0, 0, berlin),
			want: []string{
				"Wed 28.10. 17:00 to Wed 28.10. 17:45: Piano, of a series",
				"Fri 30.10. 17:00 to Fri 30.10. 17:45: Piano, of a series",
				"Sat 31.10. to Sun 01.11.: Birthday of Eli, of a series",
				"Sat 31.10. 23:00 to Sun 01.11. 00:00: Call with Mum, of a series",
				"Mon 02.11. 17:30 to Mon 02.11. 18:15: Piano, of a series",
			},
		},
		{
			file: "outlook", name: "Calendar",
			from: time.Date(2026, 10, 14, 0, 0, 0, 0, berlin), to: time.Date(2026, 11, 14, 0, 0, 0, 0, berlin),
			want: []string{
				"Thu 15.10. 09:00 to Thu 15.10. 10:00: Planning, of a series",
				"Fri 23.10. 04:30 to Fri 23.10. 05:30: Shift in the south, of a series",
				"Sat 24.10. 04:30 to Sat 24.10. 05:30: Shift in the south, of a series",
				"Sun 25.10. to Tue 27.10.: Away",
				"Sun 25.10. 04:30 to Sun 25.10. 05:30: Shift in the south, of a series",
				"Mon 26.10. 04:30 to Mon 26.10. 05:30: Shift in the south, of a series",
				"Thu 29.10. 09:00 to Thu 29.10. 10:00: Planning, of a series",
			},
		},
		{
			file: "nextcloud", name: "Verein", color: "#0082c9",
			from: time.Date(2026, 10, 1, 0, 0, 0, 0, berlin), to: time.Date(2026, 11, 12, 0, 0, 0, 0, berlin),
			want: []string{
				"Mon 05.10. 19:30 to Mon 05.10. 21:30: Chorprobe, of a series",
				"Mon 19.10. 19:30 to Mon 19.10. 21:30: Chorprobe, of a series",
				"Fri 30.10. 18:00 to Fri 30.10. 19:00: Chorprobe (vorgezogen), in place of Mon 25.01. 19:30",
				"Mon 09.11. 19:30 to Mon 09.11. 21:30: Chorprobe, of a series",
			},
		},
	} {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(filepath.Join("testdata", c.file+".ics"))
			if err != nil {
				t.Fatal(err)
			}
			unix := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
			for _, form := range [][]byte{unix, bytes.ReplaceAll(unix, []byte("\n"), []byte("\r\n"))} {
				f, err := ical.Parse(form)
				if err != nil {
					t.Fatal(err)
				}
				if f.Name != c.name || f.Color != c.color {
					t.Errorf("the calendar is %q in %q, want %q in %q", f.Name, f.Color, c.name, c.color)
				}
				wantEvents(t, f.Events(c.from, c.to), c.want...)
			}
		})
	}
}

func TestEvents_WhatAnInvitationSays(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "google.ics"))
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	f := parse(t, string(data))
	events := f.Events(from, from.Add(time.Hour))
	if len(events) != 2 {
		t.Fatalf("got %d events, want the fair and the review", len(events))
	}
	e := events[1]
	if e.Place != "Room 4, Hauptstraße 1" || e.Call != "https://meet.google.com/abc-defg-hij" || e.UID != "review0000000000000001@google.com" ||
		e.Text != "Numbers of Q3, please read before.\nNotes: https://example.com/q3\n\nSee you; Bo" {
		t.Errorf("got %+v", e)
	}
	want := []calendar.Person{
		{Name: "Bo Berg", Email: "bo@example.com", Answer: calendar.Accepted},
		{Email: "ana@example.com", Answer: calendar.Tentative, Me: true},
		{Name: "Diaz, Cleo", Email: "cleo@example.com"},
	}
	if !slices.Equal(e.People, want) {
		t.Errorf("people = %+v, want %+v", e.People, want)
	}

	data, err = os.ReadFile(filepath.Join("testdata", "icloud.ics"))
	if err != nil {
		t.Fatal(err)
	}
	from = time.Date(2026, 9, 26, 0, 0, 0, 0, time.UTC)
	events = parse(t, string(data)).Events(from, from.AddDate(0, 0, 2))
	if len(events) != 1 {
		t.Fatalf("got %d events, want the call", len(events))
	}
	// The addresses of iCloud are no email addresses.
	want = []calendar.Person{{Name: "Ana", Answer: calendar.Accepted}, {Name: "Dana", Answer: calendar.Accepted}}
	if e := events[0]; e.Link != "https://facetime.apple.com/join#v=1&p=abc" || !slices.Equal(e.People, want) {
		t.Errorf("got %+v", e)
	}
}

func TestEvents_WhenTheClocksChange(t *testing.T) {
	t.Parallel()
	berlin := zone(t, "Europe/Berlin")
	// 02:30 does not exist on 29 March 2026, and exists twice on 25 October.
	described := `BEGIN:VCALENDAR
BEGIN:VTIMEZONE
TZID:Mine
BEGIN:DAYLIGHT
DTSTART:19800406T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
BEGIN:STANDARD
DTSTART:19961027T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
END:VTIMEZONE
BEGIN:VEVENT
UID:1
DTSTART;TZID=Mine:20260101T023000
DURATION:PT1H
RRULE:FREQ=DAILY
SUMMARY:Night
END:VEVENT
END:VCALENDAR
`
	for _, tzid := range []string{"Mine", "Europe/Berlin", `"W. Europe Standard Time"`, "/example.org/2026/Europe/Berlin"} {
		f := parse(t, strings.ReplaceAll(described, "TZID=Mine", "TZID="+tzid))
		for day, want := range map[time.Time]string{
			time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC):  "2026-03-28T01:30:00Z",
			time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC):  "2026-03-29T01:30:00Z",
			time.Date(2026, 3, 30, 0, 0, 0, 0, time.UTC):  "2026-03-30T00:30:00Z",
			time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC): "2026-10-24T00:30:00Z",
			time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC): "2026-10-25T00:30:00Z",
			time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC): "2026-10-26T01:30:00Z",
		} {
			got := f.Events(day, day.Add(20*time.Hour))
			if len(got) != 1 || got[0].Start.Format(time.RFC3339) != want {
				t.Errorf("%s, %s: got %v, want %s", tzid, day.Format(time.DateOnly), got, want)
			}
		}
		// A day has 23 hours in March and 25 in October.
		if got := f.Events(time.Date(2026, 3, 29, 0, 0, 0, 0, berlin), time.Date(2026, 3, 30, 0, 0, 0, 0, berlin)); len(got) != 1 {
			t.Errorf("%s: %d events on the day of 23 hours", tzid, len(got))
		}
	}
}

func TestEvents_WholeDaysAreThoseOfWhoReads(t *testing.T) {
	t.Parallel()
	f := parse(t, file("UID:1\nDTSTART;VALUE=DATE:20261225\nSUMMARY:Holiday", "UID:2\nDTSTART:20261225T180000\nDTEND:20261225T190000\nSUMMARY:Dinner"))
	for _, name := range []string{"Asia/Tokyo", "America/Los_Angeles", "UTC"} {
		from := time.Date(2026, 12, 25, 0, 0, 0, 0, zone(t, name))
		wantEvents(t, f.Events(from, from.AddDate(0, 0, 1)), "Fri 25.12. to Sat 26.12.: Holiday", "Fri 25.12. 18:00 to Fri 25.12. 19:00: Dinner")
		wantEvents(t, f.Events(from.AddDate(0, 0, 1), from.AddDate(0, 0, 2)))
	}
}

func TestEvents_OfSeries(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) // a Monday
	at := func(days ...string) (all []string) {
		for _, d := range days {
			all = append(all, d+" 09:00 to "+d+" 10:00: x, of a series")
		}
		return all
	}
	for name, c := range map[string]struct {
		event string
		want  []string
	}{
		"every second week from one before the change of the year": {
			"DTSTART:20241231T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;WKST=SU", at("Sun 27.12.", "Tue 29.12."),
		},
		"the last working day of the month": {
			"DTSTART:20200131T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", at("Thu 31.12."),
		},
		"the 31st": {"DTSTART:20260131T090000Z\nRRULE:FREQ=MONTHLY", at("Thu 31.12.")},
		"so many times": {
			"DTSTART:20261220T090000Z\nRRULE:FREQ=DAILY;COUNT=3", at("Mon 21.12.", "Tue 22.12."),
		},
		"so many times, one of them taken out": {
			"DTSTART:20261220T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20261221T090000Z", at("Tue 22.12."),
		},
		"until a day": {"DTSTART:20261220T090000Z\nRRULE:FREQ=DAILY;UNTIL=20261222", at("Mon 21.12.", "Tue 22.12.")},
		"until a time without a zone": {
			"DTSTART:20261220T090000Z\nRRULE:FREQ=DAILY;UNTIL=20261222T090000", at("Mon 21.12.", "Tue 22.12."),
		},
		"that is over":    {"DTSTART:20201220T090000Z\nRRULE:FREQ=DAILY;UNTIL=20211222", nil},
		"that is to come": {"DTSTART:20270301T090000Z\nRRULE:FREQ=DAILY", nil},
		"a beginning that the rule does not lead to": {
			"DTSTART:20261222T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=TH", at("Tue 22.12.", "Thu 24.12.", "Thu 31.12."),
		},
		"a day that is in it twice": {
			"DTSTART:20261222T090000Z\nRRULE:FREQ=WEEKLY\nRDATE:20261222T090000Z,20261229T090000Z,20261230T090000Z/PT5H", at("Tue 22.12.", "Tue 29.12.", "Wed 30.12."),
		},
		"small letters": {"DTSTART:20261222T090000Z\nRRULE:freq=weekly;", at("Tue 22.12.", "Tue 29.12.")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			event := "UID:1\nDURATION:PT1H\nSUMMARY:x\n" + c.event
			wantEvents(t, parse(t, file(event)).Events(from, from.AddDate(0, 0, 11)), c.want...)
		})
	}
}

// One that lasts for days is still going on after its beginning.
func TestEvents_OfALongSeries(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	f := parse(t, file(
		"UID:1\nDTSTART:20260105T080000Z\nDTEND:20260109T160000Z\nRRULE:FREQ=WEEKLY\nSUMMARY:Course",
		"UID:2\nDTSTART;VALUE=DATE:20260104\nDTEND;VALUE=DATE:20260111\nRRULE:FREQ=WEEKLY\nSUMMARY:On duty",
	))
	wantEvents(t, f.Events(from, from.Add(time.Hour)),
		"Sun 20.12. to Sun 27.12.: On duty, of a series",
		"Mon 21.12. 08:00 to Fri 25.12. 16:00: Course, of a series")
}

func TestEvents_OnlyTheLatestVersionCounts(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	f := parse(t, file(
		"UID:1\nSEQUENCE:2\nDTSTART:20261225T100000Z\nSUMMARY:new",
		"UID:1\nSEQUENCE:1\nDTSTART:20261225T090000Z\nSUMMARY:old",
		"UID:2\nSEQUENCE:1\nRECURRENCE-ID:20261225T110000Z\nDTSTART:20261225T120000Z\nSUMMARY:new",
		"UID:2\nRECURRENCE-ID:20261225T110000Z\nDTSTART:20261225T130000Z\nSUMMARY:old",
		"DTSTART:20261225T140000Z\nSUMMARY:without a UID",
		"DTSTART:20261225T140000Z\nSUMMARY:without one too",
		"UID:3\nSUMMARY:without a time",
		"UID:4\nDTSTART:20261225T080000Z\nRRULE:FREQ=DAILY\nSTATUS:CANCELLED\nSUMMARY:cancelled",
		"UID:4\nDTSTART:20261225T080000Z\nRECURRENCE-ID:20261225T080000Z\nSUMMARY:cancelled with it",
	))
	wantEvents(t, f.Events(from, from.AddDate(0, 0, 1)),
		"Fri 25.12. 10:00 to Fri 25.12. 10:00: new",
		"Fri 25.12. 12:00 to Fri 25.12. 12:00: new, in place of Fri 25.12. 11:00",
		"Fri 25.12. 14:00 to Fri 25.12. 14:00: without a UID",
		"Fri 25.12. 14:00 to Fri 25.12. 14:00: without one too")
}

// Rules that strangers can send. The library that computes them would look for the
// next time for ever, fill the memory, or panic.
func TestEvents_OfRulesThatDoHarm(t *testing.T) {
	t.Parallel()
	all := func(n int) string {
		var s []string
		for i := range n {
			s = append(s, strconv.Itoa(i))
		}
		return strings.Join(s, ",")
	}
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	for _, rule := range []string{
		"FREQ=HOURLY;INTERVAL=24;BYHOUR=5",
		"FREQ=MINUTELY;INTERVAL=1440;BYMINUTE=5",
		"FREQ=SECONDLY;INTERVAL=86400;BYSECOND=5",
		"FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYHOUR=1,2,3,4,5;BYMINUTE=" + all(60) + ";BYSECOND=" + all(60),
		"FREQ=SECONDLY;BYHOUR=3;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=MINUTELY;BYMINUTE=3;BYYEARDAY=366;BYMONTH=1",
		"FREQ=SECONDLY;BYSETPOS=5",
		"FREQ=HOURLY;BYDAY=2MO",
		"FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30",
		"FREQ=MONTHLY;BYDAY=53MO",
		"FREQ=MONTHLY;BYDAY=-53MO",
		"FREQ=YEARLY;BYEASTER=1000",
		"FREQ=DAILY;INTERVAL=99999999999",
		"FREQ=DAILY;UNTIL=never",
		"FREQ=NEVER",
		"BYDAY=MO",
		"FREQ=DAILY;BYMONTHDAY=" + strings.Repeat("1,", 600) + "1",
	} {
		f := parse(t, file("UID:1\nDTSTART:20261225T100000Z\nSUMMARY:x\nRRULE:"+rule))
		if got := f.Events(from, from.AddDate(0, 0, 60)); len(got) != 1 {
			t.Errorf("%.60s: %d events, want the first", rule, len(got))
		}
	}
	for _, rule := range []string{"FREQ=SECONDLY", "FREQ=SECONDLY;COUNT=900000000", "FREQ=MINUTELY"} {
		f := parse(t, file("UID:1\nDTSTART:20000101T000000Z\nSUMMARY:x\nRRULE:"+rule))
		if got := f.Events(from, from.AddDate(0, 0, 60)); len(got) > 2001 {
			t.Errorf("%s: %d events", rule, len(got))
		}
	}
}

// It has taken place more than a hundred thousand times before.
func TestEvents_OfASeriesThatHasGoneOnForLong(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	f := parse(t, file("UID:1\nDTSTART:19950101T013000Z\nSUMMARY:x\nRRULE:FREQ=HOURLY;INTERVAL=2"))
	wantEvents(t, f.Events(from, from.Add(4*time.Hour)),
		"Fri 25.12. 07:30 to Fri 25.12. 07:30: x, of a series", "Fri 25.12. 09:30 to Fri 25.12. 09:30: x, of a series")
}

func TestEvents_RoomsAreNoPeople(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	f := parse(t, file("UID:1\nDTSTART:20261225T090000Z\nATTENDEE;CUTYPE=RESOURCE:mailto:projector@example.com\n"+
		"ATTENDEE;CUTYPE=ROOM:mailto:room@example.com\nATTENDEE:MAILTO:cleo@example.com\nORGANIZER;CN=Bo:mailto:bo@example.com"))
	want := []calendar.Person{{Name: "Bo", Email: "bo@example.com", Answer: calendar.Accepted}, {Email: "cleo@example.com"}}
	if got := f.Events(from, from.AddDate(0, 0, 1)); len(got) != 1 || !slices.Equal(got[0].People, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Every hour while people work is a rule that somebody can have.
func TestEvents_OfHours(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC) // a Friday
	f := parse(t, file("UID:1\nDTSTART:20200101T090000Z\nSUMMARY:x\nRRULE:FREQ=HOURLY;BYHOUR=9,10;BYDAY=MO,FR"))
	wantEvents(t, f.Events(from, from.AddDate(0, 0, 4)),
		"Fri 25.12. 09:00 to Fri 25.12. 09:00: x, of a series", "Fri 25.12. 10:00 to Fri 25.12. 10:00: x, of a series",
		"Mon 28.12. 09:00 to Mon 28.12. 09:00: x, of a series", "Mon 28.12. 10:00 to Mon 28.12. 10:00: x, of a series")
}

func TestEvents_OfAFileWithTooMany(t *testing.T) {
	t.Parallel()
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	var events []string
	for i := range 100 {
		events = append(events, "UID:"+strconv.Itoa(i)+"\nDTSTART:20261225T000000Z\nRRULE:FREQ=MINUTELY")
	}
	if got := len(parse(t, file(events...)).Events(from, from.AddDate(0, 0, 60))); got < 10_000 || got > 12_100 {
		t.Errorf("got %d events", got)
	}
}

func TestParse_OfWhatIsNoCalendar(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"nothing":       "",
		"a page":        "<!DOCTYPE html>\n<html><title>Sign in: please</title></html>",
		"another thing": "BEGIN:VCARD\nEND:VCARD\n",
		"no beginning":  "SUMMARY:x\nBEGIN:VCALENDAR\nEND:VCALENDAR\n",
		"only an end":   "END:VCALENDAR\n",
		"cut off":       "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:1\nDTSTART:20261225T100000Z\nEND:VEVENT\n",
	} {
		if _, err := ical.Parse([]byte(data)); calendar.CodeOf(err) != calendar.NotACalendar {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// What cannot be read is left out, and the rest is shown.
	f := parse(t, "\ufeffBEGIN:VCALENDAR\nNAME:Mine\nX-APPLE-CALENDAR-COLOR:red\nnonsense\n;x\nX;Y\nX;Y=\"z\n"+file("UID:1\nDTSTART:20261225T100000Z\nSUMMARY:x")[len("BEGIN:VCALENDAR\n"):])
	if f.Name != "Mine" || f.Color != "" || len(f.Events(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC))) != 1 {
		t.Errorf("got %+v", f)
	}
}

// FuzzParse looks for files that stop the program or keep it busy.
func FuzzParse(f *testing.F) {
	for _, name := range []string{"google", "icloud", "outlook", "nextcloud"} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".ics"))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(data))
	}
	f.Add(file("UID:1\nDTSTART;TZID=\"a:b\":20261225T100000\nDURATION:-P1W2DT3H\nRRULE:FREQ=HOURLY;BYHOUR=1;BYSETPOS=-1\nEXDATE:20261225"))
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, data string) {
		file, err := ical.Parse([]byte(data))
		if err != nil {
			return
		}
		began := time.Now()
		events := file.Events(from, from.AddDate(0, 0, 61))
		for _, e := range events {
			if e.End.Before(e.Start) || e.End.Before(from) || !e.Start.Before(from.AddDate(0, 0, 61)) {
				t.Errorf("an event from %s to %s", e.Start, e.End)
			}
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("it took %s", took)
		}
	})
}
