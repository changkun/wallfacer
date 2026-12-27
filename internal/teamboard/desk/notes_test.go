// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk_test

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/teamboard/desk"
)

func (c *computer) notes() notes.Folder { return notes.Of(c.tasks.DataDir()) }

func (c *computer) jots(title, text string) notes.Note {
	c.t.Helper()
	n, err := c.notes().Create(notes.New{Title: title, Text: text, People: []string{"Chen"}, Transcript: []notes.Line{{Speaker: "Chen", Text: "The secret."}}})
	c.ok(err)
	return n
}

func (c *computer) shares(n notes.Note) notes.Note {
	c.t.Helper()
	shared, err := c.ShareNote(c.t.Context(), n.ID)
	c.ok(err)
	return shared
}

// note returns the only note here that begins with a title.
func (c *computer) note(title string) notes.Note {
	c.t.Helper()
	var found []notes.Note
	all, err := c.notes().List("")
	c.ok(err)
	for _, e := range all {
		if e.Title == title {
			n, err := c.notes().Read(e.ID)
			c.ok(err)
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		c.t.Fatalf("there are %d notes %q of %q", len(found), title, c.titles())
	}
	return found[0]
}

func (c *computer) titles() []string {
	c.t.Helper()
	all, err := c.notes().List("")
	c.ok(err)
	titles := []string{}
	for _, e := range all {
		titles = append(titles, e.Title)
	}
	slices.Sort(titles)
	return titles
}

func (c *computer) writes(title, text string) {
	c.t.Helper()
	n := c.note(title)
	_, err := c.notes().Save(n.ID, title, text, n.Version)
	c.ok(err)
}

func (c *computer) hasNotes(titles ...string) {
	c.t.Helper()
	if got := c.titles(); !slices.Equal(got, titles) {
		c.t.Errorf("the notes are %q, want %q", got, titles)
	}
}

func TestANoteIsSharedWhenItsAuthorSaysSo(t *testing.T) {
	o := newOffice(t)
	o.hers.jots("Private", "Nobody reads this.")
	mine := o.hers.jots("Planning", "Ship it.")
	o.both()
	o.his.hasNotes()

	shared := o.hers.shares(mine)
	if !shared.Sent || shared.IsCopy() {
		t.Errorf("it is shared as %+v", shared.Shared)
	}
	if again := o.hers.shares(mine); again.Shared.ID != shared.Shared.ID {
		t.Error("it is shared twice")
	}
	told := o.his.told
	o.both()
	o.his.hasNotes("Planning")
	o.hers.hasNotes("Planning", "Private")
	his := o.his.note("Planning")
	if his.Text != "Ship it." || !his.At.Equal(mine.At) || !slices.Equal(his.People, []string{"Chen"}) || his.Shared.From != o.ada.ID || his.Transcript || his.Event != nil {
		t.Errorf("he reads %+v", his)
	}
	news, _ := o.his.News(0)
	if o.his.told == told || news.View.NotesAt == 0 {
		t.Error("nobody is told that there is a note")
	}
	told = o.his.told
	o.his.sync()
	if o.his.told != told {
		t.Error("the page is told of nothing")
	}

	// Both write in it, one after the other.
	o.his.writes("Planning", "Ship it on Monday.")
	o.his.NoteWritten()
	o.his.ok(o.his.Sync(t.Context(), false))
	if !o.his.note("Planning").Sent {
		t.Error("she does not get what he has written")
	}
	o.hers.sync()
	if n := o.hers.note("Planning"); n.Text != "Ship it on Monday." || n.IsCopy() || !n.Transcript {
		t.Errorf("she reads %+v", n)
	}
	o.hers.writes("Planning", "Ship it on Tuesday.")
	o.both()
	if n := o.his.note("Planning"); n.Text != "Ship it on Tuesday." || n.Shared.Kept != "" {
		t.Errorf("he reads %+v", n)
	}
	o.his.hasNotes("Planning")
}

func TestANoteThatBothHaveWrittenIn(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.both()
	o.hers.writes("Planning", "Hers.")
	o.his.writes("Planning", "His.")
	o.both()
	if n := o.hers.note("Planning"); n.Text != "Hers." || n.Shared.Kept != "" {
		t.Errorf("she was first and reads %+v", n)
	}
	o.hers.hasNotes("Planning")
	n, mine := o.his.note("Planning"), o.his.note("Planning (my version)")
	if n.Text != "Hers." || n.Shared.Kept != mine.ID || mine.Text != "His." || mine.Shared != nil {
		t.Errorf("he reads %+v, and his own is %+v", n, mine)
	}
}

func TestANoteIsTakenBack(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.hers.shares(o.hers.jots("Budget", "Too much."))
	o.both()
	if err := o.his.TakeNoteBack(t.Context(), o.his.note("Planning").ID); !client.IsRefused(err, "note_not_shared_by_you") {
		t.Errorf("he takes back what she has shared: %v", err)
	}
	o.his.hasNotes("Budget", "Planning")

	o.his.writes("Budget", "Too little.") // which she does not have yet
	for _, title := range []string{"Planning", "Budget"} {
		o.hers.ok(o.hers.TakeNoteBack(t.Context(), o.hers.note(title).ID))
		if n := o.hers.note(title); n.Shared != nil {
			t.Errorf("it is still shared as %+v", n.Shared)
		}
	}
	o.hers.ok(o.hers.TakeNoteBack(t.Context(), o.hers.note("Planning").ID)) // which changes nothing
	o.both()
	o.his.hasNotes("Budget")
	if n := o.his.note("Budget"); n.Shared != nil || n.Text != "Too little." {
		t.Errorf("what he has written is %+v", n)
	}
	o.hers.hasNotes("Budget", "Planning")
}

// Another computer of the same person has a copy, too, and what they take back there stays.
func TestMyOtherComputerHasTheNote(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	other := o.computer(o.hers.Board(), o.ada.Computer())
	other.sync()
	if n := other.note("Planning"); !n.IsCopy() || n.Shared.From != o.ada.ID {
		t.Errorf("her other computer has %+v", n.Shared)
	}
	other.ok(other.TakeNoteBack(t.Context(), other.note("Planning").ID))
	o.hers.sync()
	for _, c := range []*computer{o.hers, other} {
		if n := c.note("Planning"); n.Shared != nil {
			t.Errorf("it is still shared as %+v", n.Shared)
		}
	}
}

func TestWithoutTheBoardTheNotesOfOthersGo(t *testing.T) {
	for name, goes := range map[string]func(o *office){
		"taken down": func(o *office) { o.hers.ok(o.hers.at.TakeDown(t.Context(), o.hers.Board(), nil)) },
		"no server":  func(o *office) { o.his.joined = false },
		"no member":  func(o *office) { o.Remove(o.bob) },
		"left":       func(o *office) { o.his.ok(o.his.Leave(t.Context())) },
	} {
		t.Run(name, func(t *testing.T) {
			o := newOffice(t)
			o.his.Prove(time.Now())
			o.hers.shares(o.hers.jots("Planning", "Ship it."))
			o.hers.shares(o.hers.jots("Budget", "Too much."))
			o.his.shares(o.his.jots("Lunch", "Pizza."))
			o.both()
			o.his.hasNotes("Budget", "Lunch", "Planning")
			o.his.writes("Budget", "Too little.")
			goes(o)
			_ = o.his.Sync(t.Context(), true) // it fails, which is what this is about
			o.his.hasNotes("Budget", "Lunch")
			if n := o.his.note("Lunch"); n.Text != "Pizza." || !n.Transcript {
				t.Errorf("his own is %+v", n)
			}
			if n := o.his.note("Budget"); n.Shared != nil {
				t.Errorf("what he has written is shared as %+v", n.Shared)
			}
		})
	}
}

// A computer that was asleep asks for the board before the server has seen its keys again. That
// is no reason to give up what was written in a note.
func TestAfterASleepTheNotesAreStillThere(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.both()
	o.his.writes("Planning", "Ship it on Monday.")
	o.his.Prove(time.Now().Add(-25 * time.Hour))
	at := o.URL
	o.URL = servesFrom(t, func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteError(w, http.StatusNotFound, httpjson.Error{Code: "not_found", Message: "There is nothing here."})
	})
	if err := o.his.Sync(t.Context(), true); err == nil {
		t.Error("the board is there")
	}
	if news, _ := o.his.News(0); news.State != desk.Asking {
		t.Errorf("the state is %s", news.State)
	}
	o.URL = at
	o.both()
	o.his.hasNotes("Planning")
	if n := o.hers.note("Planning"); n.Text != "Ship it on Monday." {
		t.Errorf("she reads %+v", n)
	}
}

// A server that is away changes nothing here, and what was written meanwhile is sent later.
func TestNotesWithoutTheServer(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.both()
	o.Down(true)
	private := o.hers.jots("Private", "Nobody reads this.")
	if _, err := o.hers.ShareNote(t.Context(), private.ID); err == nil || o.hers.note("Private").Shared != nil {
		t.Errorf("a note is shared with nobody: %v", err)
	}
	if err := o.hers.TakeNoteBack(t.Context(), o.hers.note("Planning").ID); err == nil || o.hers.note("Planning").Shared == nil {
		t.Errorf("a note is taken back from others who still have it: %v", err)
	}
	o.his.writes("Planning", "Ship it on Monday.")
	o.his.NoteWritten()
	if err := o.his.Sync(t.Context(), false); err == nil || o.his.note("Planning").Sent {
		t.Errorf("err = %v", err)
	}
	o.Down(false)
	o.his.sync()
	o.hers.sync()
	if n := o.hers.note("Planning"); n.Text != "Ship it on Monday." {
		t.Errorf("she reads %+v", n)
	}
}

// One note that the server does not take holds up no other one, and is not asked about without end.
func TestOneNoteHoldsUpNoOther(t *testing.T) {
	o := newOffice(t)
	long := o.hers.shares(o.hers.jots("Long", "Short."))
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.both()
	o.hers.writes("Long", strings.Repeat("Long. ", 80_000))
	o.hers.writes("Planning", "Ship it on Monday.")
	var asked atomic.Int32
	at := o.URL
	server, err := url.Parse(at)
	o.hers.ok(err)
	o.URL = servesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, long.Shared.ID) {
			asked.Add(1)
		}
		(&httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) { p.SetURL(server) }}).ServeHTTP(w, r)
	})
	o.hers.sync()
	o.hers.ok(o.hers.Sync(t.Context(), false))
	if n := asked.Load(); n != 1 {
		t.Errorf("the server is asked %d times about the one that it does not take", n)
	}
	o.his.sync()
	if n := o.his.note("Planning"); n.Text != "Ship it on Monday." {
		t.Errorf("he reads %+v", n)
	}
	if n := o.hers.note("Long"); n.Sent || n.Shared == nil {
		t.Errorf("the long one is shared as %+v, sent %v", n.Shared, n.Sent)
	}
	o.hers.writes("Long", "Short again.")
	o.both()
	if n := o.his.note("Long"); n.Text != "Short again." {
		t.Errorf("he reads %+v", n)
	}
}

// A server that is ill while one note is read has the rest wait, and nothing is lost.
func TestTheServerGoesWhileNotesAreRead(t *testing.T) {
	o := newOffice(t)
	o.hers.shares(o.hers.jots("Planning", "Ship it."))
	o.hers.shares(o.hers.jots("Budget", "Too much."))
	at := o.URL
	server, err := url.Parse(at)
	o.hers.ok(err)
	var ill atomic.Bool
	ill.Store(true)
	o.URL = servesFrom(t, func(w http.ResponseWriter, r *http.Request) {
		if ill.Load() && strings.Contains(r.URL.Path, "/notes/") {
			httpjson.WriteError(w, http.StatusServiceUnavailable, httpjson.Error{Code: "ill", Message: "Not now."})
			return
		}
		(&httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) { p.SetURL(server) }}).ServeHTTP(w, r)
	})
	_ = o.his.Sync(t.Context(), true) // it can fail or not
	o.his.hasNotes()
	if news, _ := o.his.News(0); news.View.NotesAt != 0 {
		t.Error("the page is told that the notes are here")
	}
	ill.Store(false)
	o.his.sync()
	o.his.hasNotes("Budget", "Planning")
}
