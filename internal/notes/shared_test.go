// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/teamboard"
)

const boardID = "app"

var said = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

// theirs is a note on the board that somebody has shared.
func theirs(id, by, title, text string, version int64) teamboard.Note {
	return teamboard.Note{ID: id, Title: title, Text: text, At: said, People: []string{"Bo"}, Project: "p1", SharedBy: by, Version: version}
}

// a returns a function that fails the test for an error, and gives on the value otherwise.
func a[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// onBoard returns the only note that is on the board.
func onBoard(t *testing.T, f notes.Folder) notes.Note {
	t.Helper()
	all := a[[]notes.Note](t)(f.OnBoard(boardID))
	if len(all) != 1 {
		t.Fatalf("there are %d notes of the board, want 1: %+v", len(all), all)
	}
	return all[0]
}

func titles(t *testing.T, f notes.Folder) (all []string) {
	t.Helper()
	for _, e := range a[[]notes.Entry](t)(f.List("")) {
		all = append(all, e.Title)
	}
	slices.Sort(all)
	return all
}

// TestShare checks that a note knows whether the others have what it says now.
func TestShare(t *testing.T) {
	f := notes.In(t.TempDir())
	n := a[notes.Note](t)(f.Create(notes.New{Title: "Planning", Text: "Ship it.", At: said}))
	if n.Sent || n.IsCopy() {
		t.Error("a note that nobody has shared is on a board")
	}
	n = a[notes.Note](t)(f.Share(n, notes.Sharing{Board: boardID, ID: "n1", Version: 1}))
	if !n.Sent || n.IsCopy() {
		t.Errorf("it is shared as %+v", n.Shared)
	}
	for what, change := range map[string]func() error{
		"the text":    func() error { _, err := f.Save(n.ID, "Planning", "Ship it now.", n.Version); return err },
		"the project": func() error { return f.MoveToProject(n.ID, "p1") },
		"the people": func() error {
			_, err := f.AddTranscript(n.ID, []notes.Line{{Speaker: "Bo", Text: "Yes.", At: notes.Untimed}})
			return err
		},
	} {
		before := a[notes.Note](t)(f.Share(onBoard(t, f), notes.Sharing{Board: boardID, ID: "n1", Version: 1}))
		n = before
		ok(t, change())
		if onBoard(t, f).Sent {
			t.Errorf("%s is another one, and the others have it", what)
		}
	}
	// Whoever reads the note at that moment has shared what they have read, and not more.
	now := onBoard(t, f)
	a[notes.Note](t)(f.Save(now.ID, now.Title, "Something else", now.Version))
	a[notes.Note](t)(f.Share(now, notes.Sharing{Board: boardID, ID: "n1", Version: 2}))
	if onBoard(t, f).Sent {
		t.Error("what was written meanwhile counts as sent")
	}
	if other := a[[]notes.Note](t)(f.OnBoard("other")); len(other) > 0 {
		t.Errorf("another board has %+v", other)
	}
}

// TestReceive checks that a note of somebody else is one of the folder, for people and agents,
// and that only the one who shared it does more with it than write in it.
func TestReceive(t *testing.T) {
	dir := t.TempDir()
	f := notes.In(dir)
	ok(t, f.Receive(boardID, "ada", theirs("n1", "bo", "Planning", "Ship it.\n\n- soon", 3)))
	n := onBoard(t, f)
	if !n.IsCopy() || !n.Sent || n.Shared.Version != 3 || n.Title != "Planning" || n.Text != "Ship it.\n\n- soon" ||
		!n.At.Equal(said) || !reflect.DeepEqual(n.People, []string{"Bo"}) || n.Project != "p1" {
		t.Errorf("the note is %+v, shared as %+v", n, n.Shared)
	}
	if told := f.Tell("p1", ""); !strings.Contains(told, "The notes of this workspace") {
		t.Errorf("an agent is told %q", told)
	}
	for what, do := range map[string]func() error{
		"to write it up": func() error { _, err := f.Begin(n.ID); return err },
		"to record":      func() error { _, _, err := f.Record(n.ID, false); return err },
		"a transcript":   func() error { _, err := f.AddTranscript(n.ID, []notes.Line{{Speaker: "Bo", Text: "Yes."}}); return err },
		"to delete it":   func() error { return f.Delete(n.ID) },
	} {
		if err := do(); !errors.Is(err, notes.ErrNotYours) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, n.ID, "sound")); err == nil {
		t.Error("there is a folder for sound")
	}
	a[notes.Note](t)(f.Save(n.ID, n.Title, "Ship it today.", n.Version))
	if onBoard(t, f).Sent {
		t.Error("what is written in it counts as sent")
	}
}

// TestReceive_Own checks that a note of the person is not there twice when its folder does not
// know that it was shared.
func TestReceive_Own(t *testing.T) {
	f := notes.In(t.TempDir())
	own := a[notes.Note](t)(f.Create(notes.New{Title: "Planning", Text: "Ship it.", At: said, People: []string{"Bo"}, Project: "p1"}))
	ok(t, f.Receive(boardID, "ada", theirs("n1", "ada", "Planning", "Ship it.", 2)))
	if n := onBoard(t, f); n.ID != own.ID || n.IsCopy() || !n.Sent || n.Shared.Version != 2 {
		t.Errorf("it is %+v, shared as %+v", n, n.Shared)
	}
	// One that says something else can be another one, as from another computer of the person.
	ok(t, f.Receive(boardID, "ada", theirs("n2", "ada", "Planning", "Wait.", 1)))
	// And that of somebody else is theirs, whatever it says.
	a[notes.Note](t)(f.Create(notes.New{Title: "Lunch", At: said, People: []string{"Bo"}, Project: "p1"}))
	ok(t, f.Receive(boardID, "ada", theirs("n3", "bo", "Lunch", "", 1)))
	all := a[[]notes.Note](t)(f.OnBoard(boardID))
	if len(all) != 3 || len(titles(t, f)) != 4 {
		t.Errorf("there are %d notes of the board and %q in all", len(all), titles(t, f))
	}
	for _, n := range all {
		if n.IsCopy() != (n.Shared.ID != "n1") {
			t.Errorf("%s is shared as %+v", n.ID, n.Shared)
		}
	}
}

// TestTake checks that the text of the others counts, and that nothing written here is lost.
func TestTake(t *testing.T) {
	f := notes.In(t.TempDir())
	ok(t, f.Receive(boardID, "ada", theirs("n1", "bo", "Planning", "Ship it.", 1)))
	n := onBoard(t, f)

	// Nothing was written here.
	second := theirs("n1", "bo", "Plan", "Ship it soon.", 2)
	second.People, second.Project = []string{"Bo", "Chen"}, ""
	ok(t, f.Take(n, second))
	now := onBoard(t, f)
	if now.ID != n.ID || now.Title != "Plan" || now.Text != "Ship it soon." || len(now.People) != 2 || now.Project != "" || !now.Sent || now.Shared.Version != 2 || now.Shared.Kept != "" {
		t.Errorf("it is %+v, shared as %+v", now, now.Shared)
	}

	// Both have written.
	a[notes.Note](t)(f.Save(now.ID, now.Title, "Ship it on Monday.", now.Version))
	if err := f.Take(now, theirs("n1", "bo", "Plan", "Never.", 3)); !errors.Is(err, notes.ErrOvertaken) {
		t.Errorf("a note that was changed since it was read: %v", err)
	}
	ok(t, f.Take(onBoard(t, f), theirs("n1", "bo", "Plan", "Never.", 3)))
	now = onBoard(t, f)
	if now.Text != "Never." || !now.Sent || now.Shared.From != "bo" {
		t.Errorf("it is %+v, shared as %+v", now, now.Shared)
	}
	mine := a[notes.Note](t)(f.Read(now.Shared.Kept))
	if mine.Title != "Plan (my version)" || mine.Text != "Ship it on Monday." || mine.Shared != nil {
		t.Errorf("what was written here is %+v", mine)
	}

	ok(t, f.Delete(mine.ID))
	if kept := onBoard(t, f).Shared.Kept; kept != "" {
		t.Errorf("a note that was deleted is said to have my text: %s", kept)
	}

	// Both have written the same.
	a[notes.Note](t)(f.Save(now.ID, now.Title, "Maybe.", now.Version))
	same := onBoard(t, f)
	latest := teamboard.Note{ID: "n1", Title: "Plan", Text: "Maybe.", At: same.At, People: same.People, Project: same.Project, SharedBy: "bo", Version: 4}
	ok(t, f.Take(same, latest))
	if got := titles(t, f); !slices.Equal(got, []string{"Plan"}) || !onBoard(t, f).Sent {
		t.Errorf("there are %q", got)
	}
}

// TestRelease checks what is left of the notes when a board is not there any more.
func TestRelease(t *testing.T) {
	f := notes.In(t.TempDir())
	own := a[notes.Note](t)(f.Create(notes.New{Title: "Mine", Text: "Ship it.", At: said}))
	a[notes.Note](t)(f.Share(own, notes.Sharing{Board: boardID, ID: "n1", Version: 1}))
	ok(t, f.Receive(boardID, "ada", theirs("n2", "bo", "Theirs", "Ship it.", 1)))
	ok(t, f.Receive(boardID, "ada", theirs("n3", "bo", "Written in", "Ship it.", 1)))
	for _, n := range a[[]notes.Note](t)(f.OnBoard(boardID)) {
		if n.Title == "Written in" {
			a[notes.Note](t)(f.Save(n.ID, n.Title, "Ship it today.", n.Version))
		}
		ok(t, f.Release(n.ID))
	}
	if left := a[[]notes.Note](t)(f.OnBoard(boardID)); len(left) > 0 {
		t.Errorf("the board has %+v", left)
	}
	if got := titles(t, f); !slices.Equal(got, []string{"Mine", "Written in"}) {
		t.Errorf("there are %q", got)
	}
	if n := a[notes.Note](t)(f.Read(own.ID)); n.Shared != nil {
		t.Errorf("it is shared as %+v", n.Shared)
	}
	if err := f.Release("gone"); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("a note that is not there: %v", err)
	}
}
