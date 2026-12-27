// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package teamboard_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/teamboard"
)

func TestText_Cleaned(t *testing.T) {
	needs := []string{"b", "a", "b"}
	got, ok := teamboard.Text{Title: " Add  a\nparser ", Text: "\nDo it ", Criteria: " It works\n", Tags: []string{" ui", "ui", ""}, Needs: needs}.Cleaned()
	want := teamboard.Text{Title: "Add a parser", Text: "Do it", Criteria: "It works", Tags: []string{"ui"}, Needs: []string{"a", "b"}, Files: []teamboard.File{}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, ok)
	}
	if again, _ := got.Cleaned(); !reflect.DeepEqual(again, got) {
		t.Errorf("a clean text becomes %+v", again)
	}
	if !slices.Equal(needs, []string{"b", "a", "b"}) {
		t.Errorf("the text of the caller has changed: %v", needs)
	}
	many := strings.Split(strings.Repeat("x,", 60), ",")
	for i := range many {
		many[i] += strings.Repeat("y", i)[:min(i, 49)] + string(rune('A'+i))
	}
	for name, wrong := range map[string]teamboard.Text{
		"no text":          {Title: "Title"},
		"a long title":     {Text: "a", Title: strings.Repeat("ä", 201)},
		"a long text":      {Text: strings.Repeat("ä", 50_001)},
		"long criteria":    {Text: "a", Criteria: strings.Repeat("ä", 50_001)},
		"a long tag":       {Text: "a", Tags: []string{strings.Repeat("ä", 51)}},
		"many tags":        {Text: "a", Tags: many[:21]},
		"waiting for many": {Text: "a", Needs: many[:51]},
		"many files":       {Text: "a", Files: someFiles(21)},
		"a long project":   {Text: "a", Project: strings.Repeat("a", 101)},
	} {
		if _, ok := wrong.Cleaned(); ok {
			t.Errorf("%s is taken", name)
		}
	}
}

func someFiles(n int) []teamboard.File {
	files := make([]teamboard.File, n)
	for i := range files {
		files[i].ID = uuid.New()
	}
	return files
}

// The name of a file becomes one on the computers of the others.
func TestText_CleanedFiles(t *testing.T) {
	id := uuid.New()
	named := teamboard.File{File: attachment.File{ID: id, Name: "../../a\\b.png", Size: -1}, Missing: true}
	got, ok := teamboard.Text{Text: "a", Files: []teamboard.File{named, named}}.Cleaned()
	want := []teamboard.File{{File: attachment.File{ID: id, Name: "b.png"}}}
	if !ok || !slices.Equal(got.Files, want) {
		t.Errorf("got %+v, %v", got.Files, ok)
	}
}

func TestProject_Cleaned(t *testing.T) {
	at := time.Date(2026, 12, 27, 9, 0, 0, 1234, time.FixedZone("", 3600))
	spec := teamboard.ProjectSpec{Repository: "example.com/acme/app", Path: "specs/search.md"}
	got, ok := teamboard.Project{ID: "p1", Name: " Search ", Goal: " Find it\n", Specs: []teamboard.ProjectSpec{spec}, Created: at}.Cleaned()
	want := teamboard.Project{ID: "p1", Name: "Search", Goal: "Find it", Specs: []teamboard.ProjectSpec{spec}, Created: time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, ok)
	}
	for name, change := range map[string]func(*teamboard.Project){
		"no name":                 func(p *teamboard.Project) { p.Name = " " },
		"a goal without end":      func(p *teamboard.Project) { p.Goal = strings.Repeat("a", 50_000) },
		"a long ID":               func(p *teamboard.Project) { p.ID = strings.Repeat("a", 101) },
		"specs without end":       func(p *teamboard.Project) { p.Specs = slices.Repeat(p.Specs, 1001) },
		"a spec of no repository": func(p *teamboard.Project) { p.Specs = []teamboard.ProjectSpec{{Path: spec.Path}} },
		"a spec outside of it":    func(p *teamboard.Project) { p.Specs = []teamboard.ProjectSpec{{Repository: "a", Path: "../a.md"}} },
		"a spec outside, Windows": func(p *teamboard.Project) { p.Specs = []teamboard.ProjectSpec{{Repository: "a", Path: `a\..\..\a.md`}} },
		"a spec from the top":     func(p *teamboard.Project) { p.Specs = []teamboard.ProjectSpec{{Repository: "a", Path: "/etc/a.md"}} },
		"a spec with a long path": func(p *teamboard.Project) {
			p.Specs = []teamboard.ProjectSpec{{Repository: "a", Path: strings.Repeat("a", 501)}}
		},
	} {
		wrong := want
		change(&wrong)
		if _, ok := wrong.Cleaned(); ok {
			t.Errorf("%s is taken", name)
		}
	}
}

func TestNoteText_Cleaned(t *testing.T) {
	at := time.Date(2026, 12, 27, 9, 0, 0, 1234, time.FixedZone("", 3600))
	got, ok := teamboard.NoteText{Title: " What we \n said ", Text: "\nAll ", At: at}.Cleaned()
	want := teamboard.NoteText{Title: "What we said", Text: "All", At: time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC), People: []string{}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, ok)
	}
	for name, wrong := range map[string]teamboard.NoteText{
		"a long title":       {Title: strings.Repeat("ä", 501)},
		"a text without end": {Text: strings.Repeat("ä", teamboard.LongestNote+1)},
		"a long project":     {Project: strings.Repeat("a", 101)},
		"many people":        {People: slices.Repeat([]string{"Ada"}, 201)},
		"a long name":        {People: []string{strings.Repeat("ä", 501)}},
	} {
		if _, ok := wrong.Cleaned(); ok {
			t.Errorf("%s is taken", name)
		}
	}
}

func TestStanding_Cleaned(t *testing.T) {
	at := time.Date(2026, 12, 27, 9, 0, 0, 1234, time.FixedZone("", 3600))
	got, ok := teamboard.Standing{Status: teamboard.Waiting, Since: at, NeedsPerson: true, Pulls: []string{"javascript:alert(1)", "https://example.com/1"}}.Cleaned()
	want := teamboard.Standing{Status: "waiting", Since: at.Truncate(time.Microsecond), NeedsPerson: true, Pulls: []string{"https://example.com/1"}}
	if !ok || !got.Equal(want) {
		t.Errorf("got %+v, %v", got, ok)
	}
	if _, ok := (teamboard.Standing{Status: "odd"}).Cleaned(); ok {
		t.Error("a status that there is not is taken")
	}
	for name, change := range map[string]func(*teamboard.Standing){
		"status": func(s *teamboard.Standing) { s.Status = "done" }, "since": func(s *teamboard.Standing) { s.Since = at.Add(time.Second) },
		"needs_person": func(s *teamboard.Standing) { s.NeedsPerson = false }, "pulls": func(s *teamboard.Standing) { s.Pulls = nil },
	} {
		other := want
		change(&other)
		if other.Equal(want) {
			t.Errorf("with another %s it is the same", name)
		}
	}
	for status, over := range map[string]bool{teamboard.Done: true, teamboard.Cancelled: true, teamboard.Failed: false, teamboard.Backlog: false} {
		if (teamboard.Standing{Status: status}).IsOver() != over {
			t.Errorf("%s: over is %v", status, !over)
		}
	}
}

// Whoever writes the work of a task is not the one whose computer tells git of it.
func TestWork_IsSound(t *testing.T) {
	commit := strings.Repeat("0a", 20)
	sound := teamboard.Work{Repository: "example.com/acme/app", Branch: "fix/größe_2.0", Commit: commit, Target: "main"}
	pull := &teamboard.Pull{ID: "p1", Number: 7, URL: "https://example.com/7"}
	if !sound.IsSound() {
		t.Errorf("%+v is not sound", sound)
	}
	for name, change := range map[string]func(*teamboard.Work){
		"no repository": func(w *teamboard.Work) { w.Repository = "" }, "no branch": func(w *teamboard.Work) { w.Branch = "" }, "no target": func(w *teamboard.Work) { w.Target = "" },
		"an option": func(w *teamboard.Work) { w.Branch = "--upload-pack=x" }, "a place here": func(w *teamboard.Work) { w.Branch = "a:refs/heads/main" },
		"two names": func(w *teamboard.Work) { w.Target = "a b" }, "a range": func(w *teamboard.Work) { w.Target = "a..b" }, "a date": func(w *teamboard.Work) { w.Target = "a@{1}" },
		"a long name": func(w *teamboard.Work) { w.Branch = strings.Repeat("a", 251) }, "a short commit": func(w *teamboard.Work) { w.Commit = commit[:39] },
		"a name for a commit": func(w *teamboard.Work) { w.Commit = "HEAD" }, "a script": func(w *teamboard.Work) { w.Pull = &teamboard.Pull{ID: "p1", Number: 7, URL: "javascript:alert(1)"} },
		"a pull request without a number": func(w *teamboard.Work) { w.Pull = &teamboard.Pull{ID: "p1", URL: pull.URL} },
		"a pull request without an ID":    func(w *teamboard.Work) { w.Pull = &teamboard.Pull{Number: 7, URL: pull.URL} },
	} {
		work := sound
		work.Pull = pull
		change(&work)
		if work.IsSound() {
			t.Errorf("%s: %+v is sound", name, work)
		}
	}
}
