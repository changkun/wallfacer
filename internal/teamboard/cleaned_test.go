// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package teamboard_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/teamboard"
)

func TestText_Cleaned(t *testing.T) {
	needs := []string{"b", "a", "b"}
	got, ok := teamboard.Text{Title: " Add  a\nparser ", Text: "\nDo it ", Criteria: " It works\n", Tags: []string{" ui", "ui", ""}, Needs: needs}.Cleaned()
	want := teamboard.Text{Title: "Add a parser", Text: "Do it", Criteria: "It works", Tags: []string{"ui"}, Needs: []string{"a", "b"}}
	if !ok || !got.Equal(want) {
		t.Errorf("got %+v, %v", got, ok)
	}
	if again, _ := got.Cleaned(); !again.Equal(got) {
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
	} {
		if _, ok := wrong.Cleaned(); ok {
			t.Errorf("%s is taken", name)
		}
	}
	for name, change := range map[string]func(*teamboard.Text){
		"title": func(w *teamboard.Text) { w.Title = "x" }, "text": func(w *teamboard.Text) { w.Text = "x" }, "criteria": func(w *teamboard.Text) { w.Criteria = "x" },
		"tags": func(w *teamboard.Text) { w.Tags = nil }, "needs": func(w *teamboard.Text) { w.Needs = nil },
	} {
		other := want
		change(&other)
		if other.Equal(want) {
			t.Errorf("with another %s it is the same", name)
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
