// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package automation

import (
	"maps"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

var (
	noon  = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	issue = store.About{Kind: store.AboutIssue, Tracker: store.TrackerGitHub, Source: "Owner/App", ID: "7"}
	fault = store.About{Kind: store.AboutError, Source: "s1", ID: "aB"}
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantWaiting(t *testing.T, b *Book, want ...string) map[string]Event {
	t.Helper()
	events, err := b.Events()
	must(t, err)
	if got := slices.Sorted(maps.Keys(events)); !slices.Equal(got, want) {
		t.Fatalf("these events wait: %q, want %q", got, want)
	}
	return events
}

// What was decided does not come back, whether a task was made or not, and also for another
// reader of the file.
func TestBook_DecidesOnce(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	b := Open(data)
	must(t, b.Put(Event{About: issue, At: noon}))
	must(t, b.Put(Event{About: fault, At: noon}))
	wantWaiting(t, b, "error  s1 aB", "issue github owner/app 7")
	must(t, b.Take(fault, noon))
	must(t, b.Ignore(issue, noon))

	b = Open(data)
	must(t, b.Put(Event{About: issue, At: noon}))
	must(t, b.Put(Event{About: fault, At: noon}))
	wantWaiting(t, b)
	decided, err := b.Decided()
	must(t, err)
	if !maps.Equal(decided, map[string]bool{"error  s1 aB": true, "issue github owner/app 7": true}) {
		t.Errorf("decided is %v", decided)
	}
	if taken, err := b.Taken(); err != nil || len(taken) != 1 {
		t.Errorf("taken is %v, %v: what was ignored has no task", taken, err)
	}
}

// What an agent says of an event that waits no more is nothing, and it still counts for the day.
func TestBook_Read(t *testing.T) {
	t.Parallel()
	b := Open(t.TempDir())
	must(t, b.Put(Event{About: issue, At: noon}))
	said := func(e *Event) { e.Tries++ }
	for i := range MostTries {
		if wantWaiting(t, b, "issue github owner/app 7")["issue github owner/app 7"].IsRead() {
			t.Fatalf("the event is read after %d answers of no use", i)
		}
		must(t, b.Read(issue, noon.Add(time.Duration(i)*time.Hour), said))
	}
	if e := wantWaiting(t, b, "issue github owner/app 7")["issue github owner/app 7"]; !e.IsRead() {
		t.Errorf("an agent is to read %+v again", e)
	}
	must(t, b.Drop(func(e Event) bool { return e.About == issue }))
	must(t, b.Read(issue, noon.Add(3*time.Hour), said))
	wantWaiting(t, b)

	since := func(at time.Time) int {
		t.Helper()
		n, err := b.ReadSince(store.AboutIssue, at)
		must(t, err)
		return n
	}
	if n := since(noon); n != 3 {
		t.Errorf("%d events were read after noon, want 3", n)
	}
	// Those of the day before are forgotten.
	must(t, b.Read(issue, noon.Add(Day+90*time.Minute), said))
	if n := since(noon.Add(-Day)); n != 3 {
		t.Errorf("%d events are remembered, want 3", n)
	}
	if n, err := b.ReadSince(store.AboutError, noon.Add(-Day)); err != nil || n != 0 {
		t.Errorf("%d errors were read, %v", n, err)
	}
}

// A map that was given out stays as it was: others read it at the same time.
func TestBook_LeavesWhatItHasGivenOut(t *testing.T) {
	t.Parallel()
	b := Open(t.TempDir())
	must(t, b.Put(Event{About: issue, At: noon}))
	before := wantWaiting(t, b, "issue github owner/app 7")
	must(t, b.Put(Event{About: fault, At: noon}))
	must(t, b.Take(issue, noon))
	must(t, b.Drop(func(Event) bool { return true }))
	if len(before) != 1 {
		t.Errorf("the answer from before is %v", before)
	}
	wantWaiting(t, b)
}

func TestInbox_Of(t *testing.T) {
	t.Parallel()
	var i Inbox
	for _, id := range []SourceID{GitHub, Linear, Errors} {
		i.Of(id).Takes = Ask
	}
	if i.GitHub.Takes != Ask || i.Linear.Takes != Ask || i.Errors.Takes != Ask || i.Of("jira") != nil {
		t.Errorf("the choices are %+v", i)
	}
	if SourceOf(issue) != GitHub || SourceOf(fault) != Errors || SourceOf(store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear}) != Linear {
		t.Error("an event is from another source")
	}
}
