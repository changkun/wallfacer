// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
)

// work is what a workspace knows in these tests.
type work struct {
	next   string            // what becomes of the next task
	became map[string]string // by the ID of a task
	since  time.Time         // that it was asked for
}

func (w *work) Has(task string) bool { return w.became[task] != "" }

func (w *work) Make(_ notes.Note, p notes.Proposal) error {
	w.became[p.Task] = w.next
	return nil
}

func (w *work) Became(task string) string { return w.became[task] }

func (w *work) Landed(since time.Time) []string {
	w.since = since
	return []string{"“Fix the login”, 18 December"}
}

func (w *work) Open() []string { return []string{"“Write the docs” waits"} }

// eventOn is an event of a series, or of none when uid is empty, with these people.
func eventOn(days int, title, uid string, people ...calendar.Person) *calendar.Event {
	start := monday.AddDate(0, 0, days)
	e := &calendar.Event{Calendar: "work", UID: uid, Title: title, Start: start, End: start.Add(time.Hour), People: people}
	if uid == "" {
		e.UID = title + start.String()
	} else {
		e.Occurrence = &start
	}
	return e
}

func create(t *testing.T, f notes.Folder, e *calendar.Event, text string) notes.Note {
	t.Helper()
	n, err := f.ForEvent(*e)
	if err == nil && text != "" {
		n, err = f.Save(n.ID, n.Title, text, n.Version)
	}
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// writeBrief begins and ends the brief of a note.
func writeBrief(t *testing.T, f notes.Folder, id string, a *answers, w *work) (notes.Note, error) {
	t.Helper()
	if n, err := f.BeginBrief(id); err != nil || n.Brief.State != notes.Writing {
		t.Fatalf("BeginBrief = %+v, %v", n.Brief, err)
	}
	n, err := f.WriteBrief(t.Context(), id, a.agent, w)
	if read, readErr := f.Read(id); readErr != nil || read.Brief.State != n.Brief.State || read.Brief.Text != n.Brief.Text {
		t.Fatalf("the file has %+v, %v, want %+v", read.Brief, readErr, n.Brief)
	}
	return n, err
}

// The agent gets the notes that matter for the event, and what became of what they
// proposed.
func TestBrief(t *testing.T) {
	f := notes.In(t.TempDir())
	me, anna, ben, carl := calendar.Person{Name: "Mia", Me: true}, calendar.Person{Name: "Anna"}, calendar.Person{Name: "Ben"}, calendar.Person{Name: "Carl", Answer: calendar.Declined}
	create(t, f, eventOn(-200, "Long ago", "", me, anna), "LONG AGO")
	create(t, f, eventOn(-20, "Lunch", "", me, carl), "WITH CARL")
	create(t, f, eventOn(-15, "Interview", "", me, ben), "WITH BEN")
	create(t, f, eventOn(-14, "Planning", "p", me), "TWO WEEKS AGO")
	last := create(t, f, eventOn(-7, "Planning", "p", me), "LAST WEEK")
	create(t, f, eventOn(-6, "Planning", "p", me), "")
	create(t, f, eventOn(7, "Planning", "p", me), "NEXT WEEK")
	writeUp(t, f, last.ID, &answers{texts: []string{answer(t, "Summed up.", todo{Source: "LAST WEEK", Title: "Fix the login", For: "Ben"}, todo{Source: "LAST WEEK", Title: "Write docs"}, todo{Source: "LAST WEEK", Title: "Buy a cake"}, todo{Source: "LAST WEEK", Title: "Gone"})}})
	last, err := f.Read(last.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := &work{became: map[string]string{}}
	for i, became := range map[int]string{0: "it has landed on 18 December", 3: ""} {
		w.next = became
		if _, err := f.Accept(last.ID, last.Proposals[i].ID, w); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Dismiss(last.ID, last.Proposals[2].ID, true); err != nil {
		t.Fatal(err)
	}

	now := create(t, f, eventOn(0, "Planning", "p", me, anna, ben, carl), "Ask about the date.")
	a := &answers{texts: []string{"```markdown\nIt is the weekly planning.\n```\n"}}
	now, err = writeBrief(t, f, now.ID, a, w)
	if err != nil || now.Brief.State != notes.Written || now.Brief.Text != "It is the weekly planning." || now.Text != "Ask about the date." {
		t.Fatalf("the brief is %+v of %+v, %v", now.Brief, now, err)
	}
	var from []string
	for _, r := range now.Brief.From {
		from = append(from, r.ID)
	}
	if want := []string{"2026-12-14-planning", "2026-12-07-planning", "2026-12-06-interview"}; !slices.Equal(from, want) {
		t.Errorf("it is made from %q, want %q", from, want)
	}
	if !w.since.Equal(last.At) {
		t.Errorf("what has landed counts from %v, want the last time, %v", w.since, last.At)
	}
	asked := a.asked[0]
	for _, want := range []string{
		"Monday, 21 December 2026", "Mia, Anna, Ben\n", "Ask about the date.", "Summed up.", "LAST WEEK", "TWO WEEKS AGO", "WITH BEN",
		"- Fix the login (for Ben): it has landed on 18 December\n", "- Write docs: nobody has decided about it\n", "- Buy a cake: it was decided not to do it\n",
		"- Gone: it was a task, which was deleted\n", "- “Fix the login”, 18 December\n", "- “Write the docs” waits\n",
	} {
		if !strings.Contains(asked, want) {
			t.Errorf("the agent is not told %q", want)
		}
	}
	for _, not := range []string{"LONG AGO", "WITH CARL", "NEXT WEEK"} {
		if strings.Contains(asked, not) {
			t.Errorf("the agent is told %q", not)
		}
	}
}

// Without anything from before, it counts what has landed in the last week. When the
// calendar does not say who of the people the person is, one name in common is nothing.
func TestBrief_FirstTime(t *testing.T) {
	f := notes.In(t.TempDir())
	mia, anna, ben := calendar.Person{Name: "Mia"}, calendar.Person{Name: "Anna"}, calendar.Person{Name: "Ben"}
	create(t, f, eventOn(-3, "Lunch", "", mia, ben), "WITH BEN")
	n, w := create(t, f, eventOn(0, "Kickoff", "", mia, anna), ""), &work{}
	n, err := writeBrief(t, f, n.ID, &answers{texts: []string{"It begins."}}, w)
	if err != nil || len(n.Brief.From) != 0 || !w.since.Equal(monday.AddDate(0, 0, -7)) {
		t.Errorf("the brief is %+v since %v, %v", n.Brief, w.since, err)
	}
	create(t, f, eventOn(-2, "Dinner", "", mia, anna), "WITH ANNA")
	n, err = writeBrief(t, f, n.ID, &answers{texts: []string{"It begins again."}}, w)
	if err != nil || len(n.Brief.From) != 1 || n.Brief.From[0].Title != "Dinner" || n.Brief.Text != "It begins again." {
		t.Errorf("the brief is %+v, %v", n.Brief, err)
	}
}

func TestBrief_Fails(t *testing.T) {
	f := notes.In(t.TempDir())
	plain, err := f.Create(notes.New{Title: "Idea"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.BeginBrief(plain.ID); !errors.Is(err, notes.ErrNoEvent) {
		t.Errorf("a brief for no event: %v", err)
	}
	n := create(t, f, eventOn(0, "Planning", "p"), "")
	if _, err := writeBrief(t, f, n.ID, &answers{texts: []string{"The first."}}, &work{}); err != nil {
		t.Fatal(err)
	}
	for problem, a := range map[ask.Problem]*answers{ask.NoForm: {texts: []string{" \n"}}, ask.NoAnswer: {fails: errors.New("exit 1")}} {
		after, err := writeBrief(t, f, n.ID, a, &work{})
		if err == nil || after.Brief.State != notes.Failed || after.Brief.Problem != problem || after.Brief.Text != "The first." {
			t.Errorf("%s: the brief is %+v, %v", problem, after.Brief, err)
		}
	}
	// The server stops while it is written.
	if _, err := f.BeginBrief(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.BeginBrief(n.ID); !errors.Is(err, notes.ErrWriting) {
		t.Errorf("a second one is written at the same time: %v", err)
	}
	if err := f.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if n, err = f.Read(n.ID); err != nil || n.Brief.State != notes.Failed || n.Brief.Problem != ask.Interrupted || n.WriteUp.State != notes.NotWritten {
		t.Errorf("after a restart it is %+v, %v", n, err)
	}
}
