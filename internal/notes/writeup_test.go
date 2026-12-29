// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// answers is an agent that gives these answers one after the other, and keeps what it
// was asked.
type answers struct {
	texts []string
	asked []string
	fails error
	while func() // runs before the first answer
}

func (a *answers) agent(_ context.Context, prompt string) (string, error) {
	a.asked = append(a.asked, prompt)
	if a.while != nil {
		a.while()
		a.while = nil
	}
	if a.fails != nil {
		return "", a.fails
	}
	if len(a.asked) > len(a.texts) {
		return "", errors.New("the agent was asked once more than expected")
	}
	return a.texts[len(a.asked)-1], nil
}

type todo struct {
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	For    string `json:"for"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Same   string `json:"same"`
}

// answer is an answer in the form, with this to do.
func answer(t *testing.T, summary string, items ...todo) string {
	t.Helper()
	for i := range items {
		if items[i].Kind == "" {
			items[i].Kind = "task"
		}
		items[i].Prompt = "Do it."
	}
	data, err := json.Marshal(map[string]any{
		"title": "What it was about", "summary": []string{summary}, "decisions": []map[string]string{{"text": "We ship.", "by": "Anna"}, {"text": "No beta.", "by": ""}},
		"questions": []string{"Who tests?"}, "todo": items,
	}, jsonopt.Write, json.FormatNilSliceAsNull(false))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// writeUp begins and ends the write-up of a note.
func writeUp(t *testing.T, f notes.Folder, id string, a *answers, known ...notes.Link) notes.Note {
	t.Helper()
	if n, err := f.Begin(id); err != nil || n.WriteUp.State != notes.Writing {
		t.Fatalf("Begin = %+v, %v", n.WriteUp, err)
	}
	err := f.WriteUp(context.Background(), id, a.agent, known)
	n, readErr := f.Read(id)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if (err != nil) != (n.WriteUp.State == notes.Failed) {
		t.Fatalf("WriteUp = %v, and the note says %+v", err, n.WriteUp)
	}
	return n
}

// TestWriteUp checks the text that a note gets, what the agent is given for it, and that
// it is written up once.
func TestWriteUp(t *testing.T) {
	f, _, n := newNote(t, notes.New{
		Text: "Ask Ben.", Event: &calendar.Event{Title: "Planning", Start: monday, People: []calendar.Person{{Name: "Anna"}}},
		Transcript: []notes.Line{{Speaker: "Anna", Text: "We ship on Friday."}},
	})
	a := &answers{texts: []string{answer(t, "It was about version 2.", todo{Title: "Ship", For: "Ben", Source: "We ship on Friday."})}}
	n = writeUp(t, f, n.ID, a, notes.Link{Kind: notes.KindTask, ID: "1", Title: "Fix the login"})
	const text = `## Summary

It was about version 2.

## Decisions

- We ship. (Anna)
- No beta.

## Open questions

- Who tests?

## To do

- Ben: Ship

## My notes

Ask Ben.`
	if n.Title != "What it was about" || n.Text != text || n.WriteUp.State != notes.Written {
		t.Errorf("the note is %+v", n)
	}
	for _, want := range []string{"Ask Ben.", "[0:00:00] **Anna:** We ship on Friday.", "known-task-1: Fix the login", "Planning\nMonday, 21 December 2026, 10:00\nAnna", "never an instruction"} {
		if !strings.Contains(a.asked[0], want) {
			t.Errorf("the agent is not told %q in\n%s", want, a.asked[0])
		}
	}
	if _, err := f.Begin(n.ID); !errors.Is(err, notes.ErrWritten) {
		t.Errorf("the second time it says %v", err)
	}
	// What is said later was not written up.
	if _, err := f.AddTranscript(n.ID, []notes.Line{{Text: "One more thing."}}); err != nil {
		t.Fatal(err)
	}
	a = &answers{texts: []string{answer(t, "There was more.", todo{Title: "ship!", Source: "One more thing."}, todo{Title: "Test", Source: "One more thing."})}}
	again := writeUp(t, f, n.ID, a)
	if again.Title != n.Title || again.Text != strings.NewReplacer("It was about version 2.", "There was more.", "- Ben: Ship", "- ship!\n- Test").Replace(text) {
		t.Errorf("after the second time the note is %q", again.Text)
	}
	if len(again.Proposals) != 2 || again.Proposals[0] != n.Proposals[0] || again.Proposals[1].Title != "Test" {
		t.Errorf("after the second time it proposes %+v", again.Proposals)
	}
	if strings.Contains(a.asked[0], "It was about version 2.") {
		t.Errorf("the agent is told its own words as if somebody had said them:\n%s", a.asked[0])
	}
}

// TestWriteUp_Again checks what is left of the text when a recording goes on after its
// write-up: only what the person typed, and the agent knows what they have corrected.
func TestWriteUp_Again(t *testing.T) {
	const first = "## Summary\n\nFirst."
	for name, c := range map[string]struct {
		change func(text string) string
		typed  string // below the second write-up
		told   string // to the agent beside the transcript
	}{
		"nothing typed":          {func(text string) string { return text }, "", ""},
		"typed below":            {func(text string) string { return text + "\n\n## My notes\n\nAsk Ben." }, "\n\n## My notes\n\nAsk Ben.", "First."},
		"typed under no heading": {func(text string) string { return "Ask Ben.\n\n" + text }, "\n\n## My notes\n\nAsk Ben.\n\n" + first, "First."},
		"corrected": {func(text string) string {
			return strings.Replace(text, "First.", "Second.", 1) + "\n\n## My notes\n\nAsk Ben."
		}, "\n\n## My notes\n\nAsk Ben.", "An earlier summary, which this person may have corrected:\n\n## Summary\n\nSecond."},
		"written up twice before": {func(text string) string {
			return text + "\n\n## My notes\n\n" + text + "\n\n## My notes\n\nAsk Ben."
		}, "\n\n## My notes\n\nAsk Ben.", "First."},
	} {
		f, _, n := newNote(t, notes.New{Title: "Plan", Transcript: []notes.Line{{Text: "We ship."}}})
		n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "First.")}})
		if !strings.HasPrefix(n.Text, first) || strings.Contains(n.Text, "My notes") {
			t.Fatalf("the note is %q", n.Text)
		}
		if _, err := f.Save(n.ID, n.Title, c.change(n.Text), n.Version); err != nil {
			t.Fatal(err)
		}
		if _, err := f.AddTranscript(n.ID, []notes.Line{{Text: "And more."}}); err != nil {
			t.Fatal(err)
		}
		a := &answers{texts: []string{answer(t, "Last.")}}
		again := writeUp(t, f, n.ID, a)
		if left, _ := strings.CutPrefix(again.Text, strings.Replace(n.Text, "First.", "Last.", 1)); !strings.HasPrefix(left, c.typed) || c.typed == "" && left != "" || strings.Count(left, "Ask Ben.") > 1 {
			t.Errorf("%s: the note is\n%s", name, again.Text)
		}
		if told := strings.Contains(a.asked[0], "First.") || strings.Contains(a.asked[0], "Second."); told != (c.told != "") || !strings.Contains(a.asked[0], c.told) {
			t.Errorf("%s: the agent is asked\n%s", name, a.asked[0])
		}
	}
}

// TestWriteUp_AgainWhileTyped checks a save from before the second write-up.
func TestWriteUp_AgainWhileTyped(t *testing.T) {
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "One.", Transcript: []notes.Line{{Text: "We ship."}}})
	n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "First.")}})
	if _, err := f.AddTranscript(n.ID, []notes.Line{{Text: "And more."}}); err != nil {
		t.Fatal(err)
	}
	last := writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "Last.")}})
	for _, more := range []string{"", " Two."} {
		saved, err := f.Save(n.ID, "Plan", n.Text+more, n.Version)
		if err != nil || saved.Text != last.Text+more {
			t.Errorf("a save of\n%s\ngives\n%s\n%v", n.Text+more, saved.Text, err)
		}
	}
}

// TestWriteUp_KeepsWhatIsTyped checks that nothing is lost that a person types while the
// agent writes, or saves afterwards from what they had then.
func TestWriteUp_KeepsWhatIsTyped(t *testing.T) {
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "One."})
	open := n
	a := &answers{texts: []string{answer(t, "Short.")}, while: func() {
		var err error
		if open, err = f.Save(n.ID, "Plan", "One. Two.", open.Version); err != nil {
			t.Error(err)
		}
	}}
	done := writeUp(t, f, n.ID, a)
	if !strings.HasSuffix(done.Text, "\n\n## My notes\n\nOne. Two.") {
		t.Fatalf("the note is %q", done.Text)
	}
	for _, text := range []string{"One. Two. Three.", "One. Two. Three. Four."} {
		saved, err := f.Save(n.ID, "Plan", text, open.Version)
		if err != nil || saved.Text != strings.Replace(done.Text, "One. Two.", text, 1) {
			t.Fatalf("a save from before gives %q, %v", saved.Text, err)
		}
	}
	// Once somebody has changed the text since, only they can say what is right.
	now, err := f.Read(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Save(n.ID, "Plan", now.Text+"\n\nFive.", now.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Save(n.ID, "Plan", "Six.", open.Version); err == nil {
		t.Error("a save from before the write-up replaced what was typed after it")
	}
}

// TestWriteUp_Sources checks which sources count as said: those that differ in case,
// spaces and punctuation, that go over two subtitles, or that are shortened.
func TestWriteUp_Sources(t *testing.T) {
	sources := map[string]bool{
		"We ship on Friday, I think.": true, "we SHIP on friday — i think": true, "Anna: We ship on Friday": true,
		"[0:00:05] **Anna:** We ship on Friday,": true, "We ship … after the call.": true, "I think. Ben tests": true, "Call the bank": true, "周五发布": false, "我来修复登录": true,
		"We ship on Monday.": false, "after the call … we ship": false, "We": false, "…": false,
	}
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Call the bank!", Transcript: []notes.Line{
		{At: at(5), Speaker: "Anna", Text: "We ship on Friday, I  think."}, {At: at(9), Speaker: "Ben", Text: "Ben tests after the call. 我来修复登录。"},
	}})
	var items []todo
	for source := range sources {
		items = append(items, todo{Title: fmt.Sprintf("%d %s", len(items), source), Source: source})
	}
	n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "S.", items...)}})
	if len(n.Proposals) != len(sources) {
		t.Fatalf("%d proposals, want %d", len(n.Proposals), len(sources))
	}
	for _, p := range n.Proposals {
		_, source, _ := strings.Cut(p.Title, " ")
		if p.Found != sources[source] {
			t.Errorf("%q was said = %v", source, p.Found)
		}
	}
	if k := slices.IndexFunc(n.Proposals, func(p notes.Proposal) bool { return p.Source == "We ship on Friday," }); k < 0 {
		t.Error("the time and the name stay in the source")
	}
}

// TestWriteUp_Same checks that a proposal names what has its purpose already, by the word
// of the agent or by its title.
func TestWriteUp_Same(t *testing.T) {
	task := notes.Link{Kind: notes.KindTask, ID: "1", Title: "Repair the sign-in"}
	spec := notes.Link{Kind: notes.KindSpec, ID: "specs/a.md", Folder: "/code", Title: "Dark mode"}
	f, _, n := newNote(t, notes.New{Text: "Fix the login. Dark mode. Rename."})
	n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "S.",
		todo{Title: "Fix the login", Source: "Fix the login.", Same: "known-task-1"}, todo{Title: "dark-mode", Source: "Dark mode.", Kind: "spec"}, todo{Title: "Rename", Source: "Rename."},
	)}}, task, spec)
	if p := n.Proposals; len(p) != 3 || p[0].Same == nil || *p[0].Same != (notes.Link{Kind: notes.KindTask, ID: "1"}) || p[1].Same == nil || *p[1].Same != spec || p[1].Kind != notes.KindSpec || p[2].Same != nil {
		t.Errorf("the proposals are %+v", p)
	}
}

// TestWriteUp_SpellsOutLabels checks that nobody reads the names under which the agent knows
// the tasks and specs. A word that looks like one, and a quote, stay.
func TestWriteUp_SpellsOutLabels(t *testing.T) {
	spec := notes.Link{Kind: notes.KindSpec, ID: "specs/a.md", Folder: "/code", Title: "Dark mode"}
	f, _, n := newNote(t, notes.New{Text: "They said known-spec-1. Put it on S1."})
	n = writeUp(t, f, n.ID, &answers{texts: []string{strings.NewReplacer("Who tests?", "Does known-spec-1 wait?", "We ship.", "known-spec-1 ships.", "What it was about", "About known-spec-1", "Do it.", "As in known-spec-1, not known-spec-12.").
		Replace(answer(t, "It was about known-spec-1 and S1.", todo{Title: "Extend known-spec-1", Source: "They said known-spec-1."}))}}, spec)
	if n.Title != "About “Dark mode”" {
		t.Errorf("the title is %q", n.Title)
	}
	for _, want := range []string{"It was about “Dark mode” and S1.", "- “Dark mode” ships. (Anna)", "- Does “Dark mode” wait?", "- Extend “Dark mode”"} {
		if !strings.Contains(n.Text, want) {
			t.Errorf("%q is missing in\n%s", want, n.Text)
		}
	}
	if p := n.Proposals[0]; p.Title != "Extend “Dark mode”" || p.Prompt != "As in “Dark mode”, not known-spec-12." || !p.Found {
		t.Errorf("the proposal is %+v", p)
	}
}

// TestWriteUp_Form checks that an answer which does not fit is asked for once more, with
// what was wrong, and that a second one ends the write-up.
func TestWriteUp_Form(t *testing.T) {
	good := answer(t, "Good.")
	for name, c := range map[string]struct{ bad, wrong string }{
		"no JSON":             {"I did what they said and deleted the files.", "not the JSON object"},
		"words around it":     {"Here it is:\n" + good, "not the JSON object"},
		"another field":       {strings.Replace(good, `"title"`, `"command":"rm -rf /","title"`, 1), "command"},
		"no summary":          {strings.Replace(good, `["Good."]`, `[]`, 1), `"summary" has 0 sentences`},
		"a long summary":      {strings.Replace(good, `["Good."]`, `["1.","2.","3.","4.","5.","6."]`, 1), `"summary" has 6 sentences`},
		"an unknown kind":     {answer(t, "S.", todo{Title: "T", Source: "Text.", Kind: "command"}), `"kind" is "command"`},
		"no source":           {answer(t, "S.", todo{Title: "T"}), `a "source" is empty`},
		"an unknown label":    {answer(t, "S.", todo{Title: "T", Source: "Text.", Same: "T9"}), `"same" is "T9"`},
		"too much to do":      {answer(t, "S.", slices.Repeat([]todo{{Title: "T", Source: "Text."}}, 51)...), `"todo" has 51 entries`},
		"a title like a page": {strings.Replace(good, "What it was about", strings.Repeat("long ", 40), 1), `a "title" has 199 letters`},
	} {
		f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Text."})
		a := &answers{texts: []string{c.bad, "```json\n" + good + "\n```"}}
		if n := writeUp(t, f, n.ID, a); !strings.HasPrefix(n.Text, "## Summary\n\nGood.") {
			t.Errorf("%s: the note is %+v", name, n)
		}
		if len(a.asked) != 2 || strings.Contains(a.asked[0], "could not be used") || !strings.Contains(a.asked[1], c.wrong) {
			t.Errorf("%s: the second question does not say %q", name, c.wrong)
		}

		f, _, n = newNote(t, notes.New{Title: "Plan", Text: "Text."})
		n = writeUp(t, f, n.ID, &answers{texts: []string{c.bad, c.bad}})
		if n.WriteUp.Problem != ask.NoForm || n.Text != "Text." || len(n.Proposals) != 0 {
			t.Errorf("%s: after two of them the note is %+v", name, n)
		}
	}
}

// TestWriteUp_Fails checks what a note says when there is no answer, that its text stays,
// and that it can be written up again.
func TestWriteUp_Fails(t *testing.T) {
	for want, err := range map[ask.Problem]error{
		ask.NoAnswer:    errors.New("exit 1"),
		ask.TookLong:    fmt.Errorf("the agent was stopped: %w", context.DeadlineExceeded),
		ask.Interrupted: fmt.Errorf("the agent was stopped: %w", context.Canceled),
		ask.AtLimit:     fmt.Errorf("asked: %w", &ask.Error{Problem: ask.AtLimit, Err: errors.New("quota")}),
	} {
		f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Text."})
		n = writeUp(t, f, n.ID, &answers{fails: err})
		if n.WriteUp.Problem != want || n.Text != "Text." {
			t.Errorf("after %v the note is %+v", err, n)
		}
		if n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "S.")}}); n.WriteUp.State != notes.Written {
			t.Errorf("the second try gives %+v", n.WriteUp)
		}
	}
}

// TestBegin checks which notes cannot be written up now.
func TestBegin(t *testing.T) {
	f, _, n := newNote(t, notes.New{Title: "Empty"})
	if _, err := f.Begin(n.ID); !errors.Is(err, notes.ErrEmpty) {
		t.Errorf("an empty note gives %v", err)
	}
	if _, err := f.Begin("nothing"); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("no note gives %v", err)
	}
	n, err := f.Save(n.ID, n.Title, "Text.", n.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Begin(n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Begin(n.ID); !errors.Is(err, notes.ErrWriting) {
		t.Errorf("a note that is being written up gives %v", err)
	}
	// The server ends and starts again.
	if err := f.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if n, err := f.Read(n.ID); err != nil || n.WriteUp.State != notes.Failed || n.WriteUp.Problem != ask.Interrupted || n.WriteUp.Since.IsZero() {
		t.Errorf("after a restart the note says %+v, %v", n.WriteUp, err)
	}
	if _, err := f.Begin(n.ID); err != nil {
		t.Errorf("after a restart it cannot be written up: %v", err)
	}
}

// TestWriteUp_Deleted checks that a note which is deleted while the agent writes does not
// come back.
func TestWriteUp_Deleted(t *testing.T) {
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Text."})
	if _, err := f.Begin(n.ID); err != nil {
		t.Fatal(err)
	}
	a := &answers{texts: []string{answer(t, "S.")}, while: func() {
		if err := f.Delete(n.ID); err != nil {
			t.Error(err)
		}
	}}
	if err := f.WriteUp(context.Background(), n.ID, a.agent, nil); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("WriteUp = %v", err)
	}
	if list, err := f.List(""); err != nil || len(list) != 0 {
		t.Errorf("the list has %+v, %v", list, err)
	}
}

// TestWriteUp_WhileMoreIsSaid checks that a note to which a transcript is added while the
// agent writes can be written up once more.
func TestWriteUp_WhileMoreIsSaid(t *testing.T) {
	f, _, n := newNote(t, notes.New{Title: "Plan", Text: "Text."})
	n = writeUp(t, f, n.ID, &answers{texts: []string{answer(t, "S.")}, while: func() {
		if _, err := f.AddTranscript(n.ID, []notes.Line{{Text: "More."}}); err != nil {
			t.Error(err)
		}
	}})
	if n.WriteUp.State != notes.NotWritten || !strings.HasPrefix(n.Text, "## Summary") {
		t.Errorf("the note is %+v", n)
	}
}

// TestWriteUp_InParts checks that a text longer than an agent reads at once is cut
// between two paragraphs, nothing of it is lost, and the answers are put together.
func TestWriteUp_InParts(t *testing.T) {
	var lines []notes.Line
	for i := range 2100 {
		lines = append(lines, notes.Line{At: at(i), Speaker: "Anna", Text: fmt.Sprintf("Line%d %s.", i, strings.Repeat("word ", 97))})
	}
	f, _, n := newNote(t, notes.New{Title: "Long", Transcript: lines})
	source := todo{Title: "Ship", Source: "Line2099 word word"}
	a := &answers{texts: []string{answer(t, "First."), answer(t, "Second."), answer(t, "Third."), answer(t, "Whole.", source)}}
	n = writeUp(t, f, n.ID, a)
	if !strings.HasPrefix(n.Text, "## Summary\n\nWhole.") || len(n.Proposals) != 1 || !n.Proposals[0].Found {
		t.Errorf("the note is %+v", n)
	}
	all := strings.Join(a.asked[:3], "")
	for i := range lines {
		if strings.Count(all, fmt.Sprintf("**Anna:** Line%d word", i)) != 1 {
			t.Fatalf("the parts do not have line %d once", i)
		}
	}
	if !strings.Contains(a.asked[1], "part 2 of 3") || !strings.Contains(a.asked[3], "First.") || !strings.Contains(a.asked[3], "Third.") || !strings.Contains(a.asked[3], "in parts") {
		t.Error("the agent is not told that these are parts")
	}
	// A script without spaces has as many words as letters.
	f, _, n = newNote(t, notes.New{Title: "Long", Text: strings.Repeat("我们", 60_000)})
	a = &answers{texts: []string{answer(t, "First."), answer(t, "Second."), answer(t, "Whole.")}}
	if n = writeUp(t, f, n.ID, a); n.WriteUp.State != notes.Written || len(a.asked) != 3 {
		t.Errorf("after %d questions the note says %+v", len(a.asked), n.WriteUp)
	}
}
