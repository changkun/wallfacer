// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var answeredAt = time.Date(2026, 12, 29, 10, 0, 0, 123456789, time.UTC)

// proposal is a block for a new task as chat.md shows it.
func proposal(title, text string) string { return "````task " + title + "\n" + text + "\n````" }

// The IDs are those that the console gave the proposals of chats from before: their tasks are
// found by them.
func TestReadChanges_Tasks(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		want   []Change
	}{
		"between texts": {
			"Two things.\n\n" + proposal("Reject an empty title", "It is accepted in `spec.go:12`.") + "\n\nAnd:\n" + proposal("**A**", "x") + "\n",
			[]Change{
				{ID: "08ba9365b16fd00d", Line: 2, Lines: 3, Title: "Reject an empty title", Text: "It is accepted in `spec.go:12`."},
				{ID: "bd09e8bc95b852dc", Line: 7, Lines: 3, Title: "A", Text: "x"},
			},
		},
		"another fence": {"```task A\nx\n```", []Change{{ID: "bd09e8bc95b852dc", Lines: 3, Title: "A", Text: "x"}}},
		"tildes, and code inside": {
			"~~~~ task A\nx\n\n```go\ny\n```\n~~~~",
			[]Change{{ID: shortName("A\nx\n\n```go\ny\n```"), Lines: 7, Title: "A", Text: "x\n\n```go\ny\n```"}},
		},
		"in a list":       {"1. First\n   ````task A\n   Do it\n   ```` \n2. Second", []Change{{ID: "8f97b6f2ebe398fa", Line: 1, Lines: 3, Title: "A", Text: "Do it"}}},
		"no title":        {"```task\nDo it\nwell\n```", []Change{{ID: "3dbe580d7e1a2a29", Lines: 4, Title: "Do it", Text: "Do it\nwell"}}},
		"no end":          {"Look:\n```task\nDo it\nwell", []Change{{ID: "3dbe580d7e1a2a29", Line: 1, Lines: 3, Title: "Do it", Text: "Do it\nwell"}}},
		"other letters":   {proposal("“Größe prüfen 🚀”", "Naïve “text”"), []Change{{ID: "1e75551d00b208fd", Lines: 3, Title: "Größe prüfen 🚀", Text: "Naïve “text”"}}},
		"only a title":    {"```task A\n```", []Change{{ID: shortName("A\n"), Lines: 2, Title: "A", Text: "A"}}},
		"only shown":      {"Write:\n\n`````md\n" + proposal("Example", "x") + "\n`````", nil},
		"another name":    {"```tasks\nx\n```\n```yaml\nx: 1\n```", nil},
		"nothing in it":   {"```task\n```", []Change{{ID: shortName("\n"), Lines: 2, State: ChangeRefused, Why: "The task is empty."}}},
		"after one there": {proposal("B", "after: 1A2B3C4D\n\nx"), []Change{{ID: shortName("B\nafter: 1A2B3C4D\n\nx"), Lines: 5, Title: "B", Text: "x", After: []Awaited{{Task: "1a2b3c4d"}}}}},
		"after others of the answer": {
			proposal("B", "After: `Parse, and check`\nx") + "\n" + proposal("Parse, and check", "y") + "\n" + proposal("C", "after: B, 1a2b3c4d, Parse\nz"),
			[]Change{
				{ID: shortName("B\nAfter: `Parse, and check`\nx"), Lines: 4, Title: "B", Text: "x", After: []Awaited{{Change: shortName("Parse, and check\ny"), Title: "Parse, and check"}}},
				{ID: shortName("Parse, and check\ny"), Line: 4, Lines: 3, Title: "Parse, and check", Text: "y"},
				{
					ID: shortName("C\nafter: B, 1a2b3c4d, Parse\nz"), Line: 7, Lines: 4, Title: "C", Text: "z",
					After: []Awaited{{Change: shortName("B\nAfter: `Parse, and check`\nx"), Title: "B"}, {Task: "1a2b3c4d"}, {Title: "Parse"}},
					State: ChangeRefused, Why: "“Parse” is neither a task of this answer nor the ID of one.",
				},
			},
		},
		"after each other": {
			proposal("A", "after: B\nx") + "\n" + proposal("B", "after: A\ny"),
			[]Change{
				{ID: shortName("A\nafter: B\nx"), Lines: 4, Title: "A", Text: "x", After: []Awaited{{Change: shortName("B\nafter: A\ny"), Title: "B"}}, State: ChangeRefused, Why: "The tasks would wait for each other."},
				{ID: shortName("B\nafter: A\ny"), Line: 4, Lines: 4, Title: "B", Text: "y", After: []Awaited{{Change: shortName("A\nafter: B\nx"), Title: "A"}}, State: ChangeRefused, Why: "The tasks would wait for each other."},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for i := range c.want {
				c.want[i].Kind = ChangeTask
			}
			if got := ReadChanges(c.answer, answeredAt); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestReadChanges_Board(t *testing.T) {
	lines := []struct {
		line string
		want Change
	}{
		{"start 1a2b3c4d", Change{Kind: ChangeStart, Task: "1a2b3c4d"}},
		{"message 1a2b3c4d: Leave running entries out: all of them.", Change{Kind: ChangeMessage, Task: "1a2b3c4d", Text: "Leave running entries out: all of them."}},
		{"  after `5E6F7A8B`: 1a2b3c4d, 9c0d1e2f", Change{Kind: ChangeAfter, Task: "5e6f7a8b", After: []Awaited{{Task: "1a2b3c4d"}, {Task: "9c0d1e2f"}}}},
		{"first 5e6f7a8b-0000-4000-8000-000000000000", Change{Kind: ChangeFirst, Task: "5e6f7a8b-0000-4000-8000-000000000000"}},
		{"stop 9c0d1e2f", Change{Kind: ChangeStop, Task: "9c0d1e2f"}},
		{"cancel 9c0d1e2f", Change{Kind: ChangeCancel, Task: "9c0d1e2f"}},

		{"message 1a2b3c4d", Change{Kind: ChangeMessage, Task: "1a2b3c4d", State: ChangeRefused, Why: "The message to 1a2b3c4d is empty."}},
		{"start the export", Change{Kind: ChangeStart, State: ChangeRefused, Why: "“start the export” does not name a task by its ID."}},
		{"after 5e6f7a8b", Change{Kind: ChangeAfter, Task: "5e6f7a8b", State: ChangeRefused, Why: "“after 5e6f7a8b” does not say which task comes first."}},
		{"after 5e6f7a8b: the parser", Change{Kind: ChangeAfter, Task: "5e6f7a8b", After: []Awaited{{Title: "the parser"}}, State: ChangeRefused, Why: "“the parser” is neither a task of this answer nor the ID of one."}},
	}
	// What only a person does is no change, however an agent writes it.
	for _, line := range []string{"merge 1a2b3c4d", "accept 1a2b3c4d", "release v1.2.0", "delete 1a2b3c4d", "archive 1a2b3c4d", "retry 1a2b3c4d", "set autoimplement: on", "Start 1a2b3c4d", "task 1a2b3c4d"} {
		lines = append(lines, struct {
			line string
			want Change
		}{line, Change{Kind: ChangeUnread, Text: line, State: ChangeRefused, Why: "“" + line + "” is none of start, message, after, first, stop and cancel."}})
	}

	var written []string
	for _, l := range lines {
		written = append(written, l.line)
	}
	answer := "I would do this:\n\n```board\n\n" + strings.Join(written, "\n") + "\n```\n\nYes?"
	got := ReadChanges(answer, answeredAt)
	if len(got) != len(lines) {
		t.Fatalf("%d changes for %d lines", len(got), len(lines))
	}
	ids := map[string]bool{}
	for i, l := range lines {
		l.want.ID, l.want.Line, l.want.Lines = got[i].ID, 2, len(lines)+3
		if !reflect.DeepEqual(got[i], l.want) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", l.line, got[i], l.want)
		}
		ids[got[i].ID] = true
	}
	if len(ids) != len(lines) {
		t.Errorf("%d lines have %d IDs", len(lines), len(ids))
	}
	if again := ReadChanges(answer, answeredAt); !reflect.DeepEqual(again, got) {
		t.Error("the same answer is read otherwise the second time")
	}
	if later := ReadChanges("```board\nstart 1a2b3c4d\n```", answeredAt.Add(time.Hour)); later[0].ID == got[0].ID {
		t.Error("a later answer that starts the task once more asks for the same change")
	}
}
