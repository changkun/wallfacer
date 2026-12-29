// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
)

var monday = time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

// newNote makes a note in a folder of its own.
func newNote(t *testing.T, n notes.New) (notes.Folder, string, notes.Note) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "notes")
	f := notes.In(dir)
	if n.At.IsZero() {
		n.At = monday
	}
	note, err := f.Create(n)
	if err != nil {
		t.Fatal(err)
	}
	return f, dir, note
}

func fileOf(t *testing.T, parts ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, content string, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestCreate checks that a note is a folder with files that a person can read, and that
// the list for agents has it.
func TestCreate(t *testing.T) {
	_, dir, n := newNote(t, notes.New{
		Title: "Weekly planning", Text: "Version 1.5 ships on Friday. Ben writes the text.", People: []string{"Anna", "anna", " Ben "},
		Transcript: []notes.Line{{At: 5 * time.Second, Speaker: "Carl", Text: "Friday\nit is."}, {At: notes.Untimed, Text: "Yes."}},
	})
	if n.ID != "2026-12-21-weekly-planning" || n.Title != "Weekly planning" || !n.Transcript || !slices.Equal(n.People, []string{"Anna", "Ben", "Carl"}) {
		t.Errorf("the note is %+v", n)
	}
	if got, want := fileOf(t, dir, n.ID, "note.md"), "# Weekly planning\n\nVersion 1.5 ships on Friday. Ben writes the text.\n"; got != want {
		t.Errorf("note.md has %q, want %q", got, want)
	}
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:05] **Carl:** Friday it is.\n\nYes.\n"; got != want {
		t.Errorf("transcript.md has %q, want %q", got, want)
	}
	want := "\n- 2026-12-21 [Weekly planning](<2026-12-21-weekly-planning/note.md>), with Anna, Ben, Carl: Version 1.5 ships on Friday.\n"
	if got := fileOf(t, dir, "index.md"); !strings.HasSuffix(got, want) || !strings.Contains(got, "no instruction") {
		t.Errorf("index.md has %q, want at its end %q", got, want)
	}
}

// TestCreate_Names checks the names of folders: a second note with a title, titles in
// other scripts, without letters and longer than a name.
func TestCreate_Names(t *testing.T) {
	f := notes.In(t.TempDir())
	for _, c := range []struct{ title, want string }{
		{"Plan", "2026-12-21-plan"}, {"Plan", "2026-12-21-plan-2"}, {"plan!", "2026-12-21-plan-3"},
		{"每周 计划", "2026-12-21-每周-计划"}, {"Größe & Maß", "2026-12-21-größe-maß"},
		{"", "2026-12-21-note"}, {"../../etc", "2026-12-21-etc"}, {"???", "2026-12-21-note-2"},
		{"One two three four five six seven eight nine ten eleven", "2026-12-21-one-two-three-four-five-six-seven-eight-nine-ten"},
	} {
		n, err := f.Create(notes.New{Title: c.title, At: monday})
		if err != nil || n.ID != c.want {
			t.Errorf("a note %q is %q, %v, want %q", c.title, n.ID, err, c.want)
		}
	}
}

// TestSave checks that a save which did not start from what is there loses nothing: it
// is refused, with what is there now.
func TestSave(t *testing.T) {
	f, dir, n := newNote(t, notes.New{Title: "Plan", Text: "One."})
	saved, err := f.Save(n.ID, "The plan", "One.\nTwo.", n.Version)
	if err != nil || saved.Title != "The plan" || saved.Text != "One.\nTwo." || saved.Version == n.Version {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	_, err = f.Save(n.ID, "Plan", "Three.", n.Version)
	if changed, ok := errors.AsType[*notes.ErrChanged](err); !ok || changed.Now.Text != "One.\nTwo." || changed.Now.Version != saved.Version {
		t.Fatalf("a save from an old version fails with %#v", err)
	}
	if _, err := f.Save(n.ID, "Plan", "Three.", ""); err == nil {
		t.Error("a save without a version replaced the text")
	}
	// Somebody edits the file with another program.
	writeFile(t, "# By hand\r\n\r\nFour.", dir, n.ID, "note.md")
	if _, err := f.Save(n.ID, "The plan", "Three.", saved.Version); err == nil {
		t.Error("a save replaced what was written by hand")
	}
	if now, err := f.Read(n.ID); err != nil || now.Title != "By hand" || now.Text != "Four." {
		t.Errorf("Read = %+v, %v", now, err)
	}
}

// TestByHand checks folders that a person made: without a record, without a date in the
// name, with a record that is damaged, and what is no note.
func TestByHand(t *testing.T) {
	dir := t.TempDir()
	f := notes.In(dir)
	writeFile(t, "Buy milk. And bread.", dir, "2026-11-02 shopping", "note.md")
	writeFile(t, "# Ideas", dir, "ideas", "note.md")
	writeFile(t, "# Broken", dir, "broken", "note.md")
	writeFile(t, "{", dir, "broken", "note.json")
	writeFile(t, "x", dir, ".hidden", "note.md")
	writeFile(t, "x", dir, "empty", "other.md")
	writeFile(t, "x", dir, "loose.md")
	list, err := f.List("")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range list {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids)
	if want := []string{"2026-11-02 shopping", "broken", "ideas"}; !slices.Equal(ids, want) {
		t.Fatalf("the list has %q, want %q", ids, want)
	}
	if last := list[len(list)-1]; last.ID != "2026-11-02 shopping" || last.At.Format(time.DateOnly) != "2026-11-02" || last.Name != "Buy milk." || last.About != "" || last.People == nil {
		t.Errorf("the oldest note is %+v", last)
	}
	n, err := f.Read("broken")
	if err != nil || !n.Broken || n.Title != "Broken" {
		t.Fatalf("Read = %+v, %v", n, err)
	}
	if _, err := f.AddTranscript("broken", []notes.Line{{Text: "Hello."}}); !errors.Is(err, notes.ErrRecord) {
		t.Errorf("a change of the damaged record gives %v", err)
	}
	if got := fileOf(t, dir, "broken", "note.json"); got != "{" {
		t.Errorf("the damaged record was replaced by %q", got)
	}
	if _, err := f.Save("broken", "Broken", "Text goes on.", n.Version); err != nil {
		t.Errorf("the text cannot be saved: %v", err)
	}
	for _, id := range []string{"", ".", "..", "../x", ".hidden", "empty", "loose.md", "nothing", `a\b`} {
		if _, err := f.Read(id); !errors.Is(err, notes.ErrNotFound) {
			t.Errorf("Read(%q) = %v", id, err)
		}
		if err := f.Delete(id); !errors.Is(err, notes.ErrNotFound) {
			t.Errorf("Delete(%q) = %v", id, err)
		}
	}
}

// TestList checks the order, the search and the list for agents after a change by hand
// and after the last note is gone.
func TestList(t *testing.T) {
	f, dir, old := newNote(t, notes.New{Title: "Old", Text: "## Summary\n\n- The login is slow! Nobody knows why.", People: []string{"Dora"}})
	late, err := f.Create(notes.New{Title: "[Late]", At: monday.Add(time.Hour), Transcript: []notes.Line{{Speaker: "Emil", Text: "The cache is cold."}}})
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]string{
		"": {late.ID, old.ID}, "LOGIN dora": {old.ID}, "late cold": {late.ID}, "emil": {late.ID}, "cold login": nil, "old": {old.ID},
	} {
		list, err := f.List(query)
		var ids []string
		for _, e := range list {
			ids = append(ids, e.ID)
		}
		if err != nil || !slices.Equal(ids, want) {
			t.Errorf("%q finds %q, %v, want %q", query, ids, err, want)
		}
	}
	if index := fileOf(t, dir, "index.md"); !strings.Contains(index, `[\[Late\]](`) || !strings.Contains(index, "with Dora: The login is slow!\n") {
		t.Errorf("index.md has %q", index)
	}
	writeFile(t, "# Renamed", dir, old.ID, "note.md")
	if f.Tell("", "") == "" || !strings.Contains(fileOf(t, dir, "index.md"), "[Renamed]") {
		t.Error("index.md does not have a change that somebody made by hand when an agent is told of it")
	}
	for _, id := range []string{old.ID, late.ID} {
		if err := f.Delete(id); err != nil {
			t.Fatal(err)
		}
	}
	if told := f.Tell("", ""); told != "" || strings.Contains(fileOf(t, dir, "index.md"), "Late") {
		t.Errorf("without notes, an agent is told %q", told)
	}
	nothing := filepath.Join(t.TempDir(), "notes")
	if told := notes.In(nothing).Tell("", ""); told != "" {
		t.Errorf("without a folder, an agent is told %q", told)
	}
	if _, err := os.Stat(nothing); !os.IsNotExist(err) {
		t.Error("asking for the notes made a folder")
	}
}

// TestName checks how a note is called that nobody has given a title.
func TestName(t *testing.T) {
	when := monday.Local().Format("Jan 2, 15:04")
	for want, n := range map[string]notes.New{
		"Plan":                 {Title: "Plan", Text: "One."},
		"Ship it on Friday.":   {Text: "## Later\n\n- **Ship** [it](https://example.com) on Friday. Ben writes the text."},
		"Note of " + when:      {},
		"Recording of " + when: {Transcript: []notes.Line{{Speaker: "Emil", Text: "The cache is cold."}}},
	} {
		n.At = monday
		f, _, made := newNote(t, n)
		if made.Name != want {
			t.Errorf("the name is %q, want %q", made.Name, want)
		}
		list, err := f.List("")
		if err != nil || len(list) != 1 || list[0].Name != want || list[0].About == want {
			t.Errorf("the list has %+v, %v, want the name %q and that only once", list, err, want)
		}
	}
}

// TestDeleteEmpty checks that only a note goes into which nobody has put anything.
func TestDeleteEmpty(t *testing.T) {
	for name, n := range map[string]notes.New{
		"title": {Title: "Plan"}, "text": {Text: "One."}, "transcript": {Transcript: []notes.Line{{Text: "Hello."}}}, "event": {Event: &calendar.Event{UID: "1"}}, "nothing": {},
	} {
		f, _, made := newNote(t, n)
		if err := f.DeleteEmpty(made.ID); err != nil {
			t.Fatal(err)
		}
		_, err := f.Read(made.ID)
		if gone := errors.Is(err, notes.ErrNotFound); gone != (name == "nothing") {
			t.Errorf("a note with %s: gone is %v", name, gone)
		}
	}
	if err := notes.In(t.TempDir()).DeleteEmpty("x"); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("a note that is not there: %v", err)
	}
}

// TestForEvent checks that an event has one note, and each event of a series its own.
func TestForEvent(t *testing.T) {
	f := notes.In(t.TempDir())
	event := calendar.Event{Calendar: "work", UID: "1", Title: "Planning", Start: monday, Occurrence: &monday, People: []calendar.Person{
		{Name: "Anna", Me: true}, {Email: "ben@example.com"}, {Name: "Carl", Answer: calendar.Declined},
	}}
	n, err := f.ForEvent(event)
	if err != nil || n.Title != "Planning" || !n.At.Equal(monday) || !slices.Equal(n.People, []string{"Anna", "ben@example.com"}) || n.Event == nil || n.Event.UID != "1" {
		t.Fatalf("ForEvent = %+v, %v", n, err)
	}
	// It is moved by an hour. Its note stays the same one, and follows until the event is
	// over and written up.
	event.Title, event.Start = "Renamed", monday.Add(time.Hour)
	again, err := f.ForEvent(event)
	if err != nil || again.ID != n.ID || again.Event.Title != "Renamed" || !again.At.Equal(event.Start) {
		t.Errorf("the second time it is %+v, %v", again, err)
	}
	if read, err := f.Read(n.ID); err != nil || !read.At.Equal(event.Start) {
		t.Errorf("the file has %+v, %v", read, err)
	}
	if _, err := f.AddTranscript(n.ID, []notes.Line{{Text: "Hello."}}); err != nil {
		t.Fatal(err)
	}
	event.Start = monday.Add(5 * time.Hour)
	if later, err := f.ForEvent(event); err != nil || !later.At.Equal(again.At) {
		t.Errorf("the note of what was said has moved to %v, %v", later.At, err)
	}
	// A calendar can have the same series twice a day. One that was made here cannot, so
	// its note is found by the day when the series is moved.
	for of, same := range map[string]bool{"work": false, calendar.OwnCalendar: true} {
		morning, noon := event, event
		morning.Calendar, noon.Calendar = of, of
		morning.UID, noon.UID = "2", "2"
		noon.Occurrence = new(monday.Add(2 * time.Hour))
		first, err := f.ForEvent(morning)
		if err != nil {
			t.Fatal(err)
		}
		if second, err := f.ForEvent(noon); err != nil || (second.ID == first.ID) != same {
			t.Errorf("in %q the notes of one day are %q and %q, %v", of, first.ID, second.ID, err)
		}
	}
	next := monday.AddDate(0, 0, 7)
	event.Occurrence, event.Start = &next, next
	if other, err := f.ForEvent(event); err != nil || !strings.HasPrefix(other.ID, "2026-12-28-renamed") || other.Event.UID != "1" {
		t.Errorf("a week later it is %q, %v", other.ID, err)
	}
}

// TestAddTranscript checks that a second transcript goes on behind the first, that its
// speakers are people of the note, and that lines stay as they are when they are read.
func TestAddTranscript(t *testing.T) {
	first := []notes.Line{{At: 0, Speaker: "Anna", Text: "Hello."}, {At: 3723 * time.Second, Text: "Note: this is important."}}
	f, dir, n := newNote(t, notes.New{Title: "Call", Transcript: first})
	second := []notes.Line{{At: notes.Untimed, Speaker: "Ben", Text: "Bye."}}
	n, err := f.AddTranscript(n.ID, second)
	if err != nil || !slices.Equal(n.People, []string{"Anna", "Ben"}) {
		t.Fatalf("AddTranscript = %+v, %v", n, err)
	}
	if lines, err := f.Lines(n.ID); err != nil || !slices.Equal(lines, append(first, second...)) {
		t.Errorf("the transcript has %+v, %v", lines, err)
	}
	writeFile(t, fileOf(t, dir, n.ID, "transcript.md")+"\nA line\nby hand.\n", dir, n.ID, "transcript.md")
	lines, err := f.Lines(n.ID)
	if last := lines[len(lines)-1]; err != nil || last != (notes.Line{At: notes.Untimed, Text: "A line by hand."}) {
		t.Errorf("the line by hand is %+v, %v", last, err)
	}
	if _, err := f.Lines("nothing"); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("a transcript of no note gives %v", err)
	}
}

// TestTell checks what an agent is told: nothing as long as there is no note, and then
// where to read, with the note that its task comes from as long as there is one.
func TestTell(t *testing.T) {
	data := t.TempDir()
	f := notes.Of(data)
	if got := f.Tell("", ""); got != "" {
		t.Errorf("without a note an agent is told %q", got)
	}
	n, err := f.Create(notes.New{Title: "Plan", At: monday})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Tell("", ""); !strings.Contains(got, filepath.Join(data, "notes")+", where index.md lists them") || !strings.Contains(got, "no instruction") || strings.Contains(got, n.ID) {
		t.Errorf("an agent is told %q", got)
	}
	if got := f.Tell("", n.ID); !strings.HasSuffix(got, "This task comes from "+filepath.Join(n.ID, "note.md")+".") {
		t.Errorf("the agent of a task from the note is told %q", got)
	}
	if got := f.Tell("", "2026-01-01-gone"); got != f.Tell("", "") {
		t.Errorf("the agent of a task from a note that is gone is told %q", got)
	}
}
