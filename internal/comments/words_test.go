// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments_test

import (
	"maps"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/comments"
)

func TestAsk(t *testing.T) {
	on := func(from, to int, said ...comments.Comment) comments.Thread {
		return comments.Thread{Path: "store.go", Anchor: comments.AnchorOf(store, comments.Lines{From: from, To: to}, false), Said: said}
	}
	person, agent := comments.Comment{Text: "Wrap it."}, comments.Comment{Agent: true, Text: "It is wrapped."}
	inFolder, removed := on(4, 4, person), on(4, 4, person)
	inFolder.Folder, removed.Removed = "repo", true
	long := strings.Repeat("a line with a `tick`\n", 30)

	for name, tt := range map[string]struct {
		thread comments.Thread
		text   string
		want   string
	}{
		"a line": {on(4, 4, person), "// new\n" + store, "**Comment 3** on `store.go`, line 5, `return err`:\n\nWrap it."},
		"lines": {on(3, 4, person), store,
			"**Comment 3** on `store.go`, lines 3 to 4:\n\n```\nfunc Get() error {\n\treturn err\n```\n\nWrap it."},
		"in one of several folders": {inFolder, store, "**Comment 3** on `repo/store.go`, line 4, `return err`:\n\nWrap it."},
		"a line that the task removed": {removed, store,
			"**Comment 3** on `store.go`, line 4 of the file before your changes, `return err`:\n\nWrap it."},
		"a line that is gone": {on(4, 4, person), "package other\n",
			"**Comment 3** on `store.go`, on lines that are not there any more, `return err`:\n\nWrap it."},
		"an empty line": {on(2, 2, person), store, "**Comment 3** on `store.go`, line 2:\n\nWrap it."},
		"a conversation": {on(4, 4, person, agent, comments.Comment{Agent: true}, comments.Comment{Text: "Why not here?"}), store,
			"**Comment 3** on `store.go`, line 4, `return err`:\n\nPerson: Wrap it.\n\nAgent: It is wrapped.\n\nPerson: Why not here?"},
		"many lines": {
			comments.Thread{Path: "store.go", Anchor: comments.AnchorOf(long, comments.Lines{From: 1, To: 30}, false), Said: []comments.Comment{person}}, long,
			"**Comment 3** on `store.go`, lines 1 to 30:\n\n```\n" + strings.Repeat("a line with a `tick`\n", 20) + "…\n```\n\nWrap it."},
	} {
		placed := []comments.Placed{comments.Place(tt.thread, tt.text)}
		if got := comments.Say("", comments.Ask(placed, 3)); got != tt.want {
			t.Errorf("%s:\n%s\n\nwant:\n%s", name, got, tt.want)
		}
	}

	// Code can have the sign that marks it.
	ticks := "a `b` ``c``\n"
	placed := []comments.Placed{comments.Place(comments.Thread{Path: "x.md", Anchor: comments.AnchorOf(ticks, comments.Lines{From: 1, To: 1}, true), Said: []comments.Comment{person}}, ticks)}
	if got := comments.Say("", comments.Ask(placed, 1)); !strings.Contains(got, "``` a `b` ``c`` ```:") {
		t.Errorf("the code is not marked as a whole: %s", got)
	}
}

func TestSay(t *testing.T) {
	asked := []comments.Asked{{No: 1, Words: "one"}, {No: 2, Words: "two"}}
	if got := comments.Say("Do this:", asked); got != "Do this:\n\none\n\ntwo" {
		t.Errorf("the message says %q", got)
	}
}

func TestNext(t *testing.T) {
	if got := comments.Next(nil); got != 1 {
		t.Errorf("the first number is %d", got)
	}
	if got := comments.Next([]comments.Asked{{No: 4}, {No: 2}}); got != 5 {
		t.Errorf("the number after 4 and 2 is %d", got)
	}
}

// TestHowToAnswer checks that the form that an agent is shown is the one that is read. An example
// in ordinary words is taken for what the person has written.
func TestHowToAnswer(t *testing.T) {
	_, answers := comments.Answers(comments.HowToAnswer)
	if text, _, _ := strings.Cut(answers[1], "\n"); !strings.HasPrefix(text, "<") || !strings.HasSuffix(text, ">") {
		t.Errorf("the example says %q", text)
	}
}

func TestAnswers(t *testing.T) {
	for name, tt := range map[string]struct {
		text, rest string
		answers    map[int]string
	}{
		"in the form": {"All done.\n\n--- comment 1\nRenamed it.\n\n--- comment 12\nIt stays:\n\n- the API has it\n", "All done.",
			map[int]string{1: "Renamed it.", 12: "It stays:\n\n- the API has it"}},
		"nearly in the form":              {"Done.\n  --- Comment 2:\r\nRenamed.\r\n", "Done.", map[int]string{2: "Renamed."}},
		"nothing else":                    {"--- comment 1\nRenamed.", "", map[int]string{1: "Renamed."}},
		"without any":                     {"Done.\n\n---\n\nAbout comment 1: renamed.", "Done.\n\n---\n\nAbout comment 1: renamed.", map[int]string{}},
		"the same number twice":           {"--- comment 1\na\n--- comment 1\nb\n", "", map[int]string{1: "a\nb"}},
		"with a message to another task":  {"Done.\n--- comment 1\nRenamed.\n--- message\nto: a1b2c3d4\n\nI renamed Get.", "Done.\n--- message\nto: a1b2c3d4\n\nI renamed Get.", map[int]string{1: "Renamed."}},
		"a number that no comment can be": {"Done.\n--- comment 99999999999999999999\nx", "Done.", map[int]string{9223372036854775807: "x"}},
		"more than a comment can have": {"--- comment 1\n" + strings.Repeat("a", 30_000), "",
			map[int]string{1: strings.Repeat("a", 19_951) + "\n\n(The rest is left out, because it is too long.)"}},
	} {
		rest, answers := comments.Answers(tt.text)
		if rest != tt.rest || !maps.Equal(answers, tt.answers) {
			t.Errorf("%s: %q and %v, want %q and %v", name, rest, answers, tt.rest, tt.answers)
		}
	}
}
