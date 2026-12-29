// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/comments"
)

const store = "package store\n\nfunc Get() error {\n\treturn err\n}\n"

// begin stores a thread on a line of the store.
func begin(t *testing.T, f comments.Folder, line int, text string) comments.Thread {
	t.Helper()
	thread, err := f.Begin(comments.Thread{Folder: "repo", Path: "store.go", Anchor: comments.AnchorOf(store, comments.Lines{From: line, To: line}, false)}, text)
	if err != nil {
		t.Fatal(err)
	}
	return thread
}

func stateOf(t *testing.T, f comments.Folder, id string) comments.State {
	t.Helper()
	threads, err := f.Threads()
	if err != nil {
		t.Fatal(err)
	}
	for _, thread := range threads {
		if thread.ID == id {
			return thread.State()
		}
	}
	return ""
}

func give(t *testing.T, f comments.Folder, first int, threads ...comments.Thread) []comments.Asked {
	t.Helper()
	placed := make([]comments.Placed, len(threads))
	for i, thread := range threads {
		placed[i] = comments.Place(thread, store)
	}
	asked := comments.Ask(placed, first)
	if err := f.Give(asked, "a1b2c3d4", ""); err != nil {
		t.Fatal(err)
	}
	return asked
}

func want(t *testing.T, f comments.Folder, id string, state comments.State) {
	t.Helper()
	if got := stateOf(t, f, id); got != state {
		t.Errorf("the thread is %q, want %q", got, state)
	}
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestFolder_States(t *testing.T) {
	f := comments.In(filepath.Join(t.TempDir(), "not there yet"))
	thread := begin(t, f, 4, "  Wrap it.\n")
	want(t, f, thread.ID, comments.Open)

	asked := give(t, f, 1, thread)
	want(t, f, thread.ID, comments.Given)
	// What is said while the agent works is for its next turn.
	must(f.Say(thread.ID, "And name the task."))(t)
	want(t, f, thread.ID, comments.Open)
	if err := f.Answer(comments.ByThread(asked, map[int]string{1: "It is wrapped."})); err != nil {
		t.Fatal(err)
	}
	want(t, f, thread.ID, comments.Open)

	thread = must(f.Threads())(t)[0]
	asked = give(t, f, 2, thread)
	if err := f.Answer(comments.ByThread(asked, map[int]string{2: "It says which."})); err != nil {
		t.Fatal(err)
	}
	want(t, f, thread.ID, comments.Answered)
	must(f.Resolve(thread.ID, true))(t)
	want(t, f, thread.ID, comments.Resolved)
	must(f.Resolve(thread.ID, false))(t)
	want(t, f, thread.ID, comments.Answered)
	must(f.Resolve(thread.ID, true))(t)
	must(f.Say(thread.ID, "One more thing."))(t)
	want(t, f, thread.ID, comments.Open)

	var said []string
	for _, c := range must(f.Threads())(t)[0].Said {
		said = append(said, c.Text)
	}
	if got := strings.Join(said, "|"); got != "Wrap it.|And name the task.|It is wrapped.|It says which.|One more thing." {
		t.Errorf("the thread has %q", got)
	}
}

func TestFolder_AgentAnswersSome(t *testing.T) {
	f := comments.In(t.TempDir())
	first, second, done := begin(t, f, 1, "Why this name?"), begin(t, f, 3, "Rename it."), begin(t, f, 4, "Wrap it.")
	asked := give(t, f, 1, first, second, done)
	must(f.Resolve(done.ID, true))(t)
	if err := f.Answer(comments.ByThread(asked, map[int]string{2: "Renamed.", 7: "There is no such comment."})); err != nil {
		t.Fatal(err)
	}
	want(t, f, first.ID, comments.Answered)
	threads := must(f.Threads())(t)
	if last := threads[0].Said[1]; !last.Agent || last.Text != "" {
		t.Errorf("the first thread ends with %+v, want that the agent said nothing", last)
	}
	if last := threads[1].Said[1]; last.Text != "Renamed." {
		t.Errorf("the second thread ends with %+v", last)
	}
	if len(threads[2].Said) != 1 {
		t.Errorf("a resolved thread got %+v", threads[2].Said)
	}
	// An answer can come a turn later, and the others are not told again that there is none.
	if err := f.Answer(comments.ByThread(asked, map[int]string{1: "It is short."})); err != nil {
		t.Fatal(err)
	}
	threads = must(f.Threads())(t)
	if len(threads[0].Said) != 3 || len(threads[1].Said) != 2 {
		t.Errorf("the threads have %d and %d comments, want 3 and 2", len(threads[0].Said), len(threads[1].Said))
	}
}

func TestFolder_WhatWasSentStays(t *testing.T) {
	f := comments.In(t.TempDir())
	thread := begin(t, f, 4, "Wrap it.")
	if got := must(f.Rewrite(thread.ID, thread.Said[0].ID, " Wrap the error. "))(t); got.Said[0].Text != "Wrap the error." {
		t.Errorf("the comment is %q", got.Said[0].Text)
	}
	asked := give(t, f, 1, thread)
	if _, err := f.Rewrite(thread.ID, thread.Said[0].ID, "x"); !errors.Is(err, comments.ErrSent) {
		t.Errorf("a comment that was sent is changed: %v", err)
	}
	if err := f.Remove(thread.ID, thread.Said[0].ID); !errors.Is(err, comments.ErrSent) {
		t.Errorf("a comment that was sent is removed: %v", err)
	}

	more := must(f.Say(thread.ID, "Soon."))(t)
	if err := f.Remove(thread.ID, more.Said[1].ID); err != nil {
		t.Fatal(err)
	}
	want(t, f, thread.ID, comments.Given)

	if err := f.TakeBack(asked); err != nil {
		t.Fatal(err)
	}
	want(t, f, thread.ID, comments.Open)
	if err := f.Remove(thread.ID, thread.Said[0].ID); err != nil {
		t.Fatal(err)
	}
	if left := must(f.Threads())(t); len(left) != 0 {
		t.Errorf("%d threads are left without a comment", len(left))
	}
	for what, err := range map[string]error{
		"removed":  f.Remove(thread.ID, thread.Said[0].ID),
		"resolved": func() error { _, err := f.Resolve(thread.ID, true); return err }(),
	} {
		if !errors.Is(err, comments.ErrNotFound) {
			t.Errorf("a thread that is gone is %s: %v", what, err)
		}
	}
}

// Somebody can have edited the file. It is not replaced by one without what they wrote.
func TestFolder_FileThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "comments.json")
	if err := os.WriteFile(broken, []byte(`{"threads": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := comments.In(dir)
	if _, err := f.Threads(); err == nil {
		t.Error("it is read as if there were no comments")
	}
	if _, err := f.Begin(comments.Thread{}, "x"); err == nil {
		t.Error("it is replaced")
	}
	if data := string(must(os.ReadFile(broken))(t)); data != `{"threads": [` {
		t.Errorf("the file is %q now", data)
	}
}

// A comment whose agent is lost can be sent again, with what was said since the last answer.
func TestFolder_AnAgentIsLost(t *testing.T) {
	told := 0
	f := comments.In(t.TempDir(), func() { told++ })
	of := func(chat string, thread comments.Thread) []comments.Asked {
		asked := comments.Ask([]comments.Placed{{Thread: thread}}, 1)
		if err := f.Give(asked, "", chat); err != nil {
			t.Fatal(err)
		}
		return asked
	}
	lost, there, never := begin(t, f, 1, "Why?"), begin(t, f, 3, "Rename it."), begin(t, f, 4, "Wrap it.")
	if err := f.Answer(comments.ByThread(of("a", lost), map[int]string{1: "It is short."})); err != nil {
		t.Fatal(err)
	}
	of("a", must(f.Say(lost.ID, "Too short."))(t))
	of("b", there)
	free := func() {
		t.Helper()
		if err := f.Free(func(t comments.Thread) bool { return t.Chat != "b" }); err != nil {
			t.Fatal(err)
		}
	}
	free()
	want(t, f, lost.ID, comments.Open)
	want(t, f, there.ID, comments.Given)
	want(t, f, never.ID, comments.Open)
	if again := must(f.Threads())(t)[0]; again.Had() != 1 || again.Chat != "" {
		t.Errorf("the thread that is free is %+v", again)
	}
	before := told
	free()
	if told == 0 || told != before {
		t.Errorf("it was told of %d changes, and then of %d", before, told)
	}
}

// The answer of an agent goes to the server of a team while the thread is given to it again. The
// next answer has its thread all the same, and what is settled goes with the next that is given.
func TestFolder_SharedThreadGivenAgain(t *testing.T) {
	f := comments.In(t.TempDir())
	thread := comments.Thread{ID: "1", Shared: "github.com/acme/widgets", Said: []comments.Comment{{ID: "a", Text: "How small?"}}}
	follow := func(thread comments.Thread) {
		t.Helper()
		if err := f.Follow([]comments.Thread{thread}); err != nil {
			t.Fatal(err)
		}
	}
	answer := func(text string) comments.Comment {
		t.Helper()
		if err := f.Answer(map[string]string{thread.ID: text}); err != nil {
			t.Fatal(err)
		}
		threads, err := f.Threads()
		if err != nil || len(threads) != 1 || len(threads[0].Said) != 1 || threads[0].Said[0].Text != text {
			t.Fatalf("after the answer %q there is %+v (%v)", text, threads, err)
		}
		return threads[0].Said[0]
	}
	drop := func(said comments.Comment) {
		t.Helper()
		if err := f.Drop(thread.ID, said); err != nil {
			t.Fatal(err)
		}
	}

	follow(thread)
	give(t, f, 1, thread)
	first := answer("Ten entries.")
	thread.Said = append(thread.Said, first, comments.Comment{ID: "b", Text: "In MB."})
	follow(thread)
	drop(first) // the server has it
	give(t, f, 2, thread)
	drop(answer("About one."))

	follow(comments.Thread{ID: "2", Shared: thread.Shared})
	if threads, err := f.Threads(); err != nil || len(threads) != 1 || threads[0].ID != "2" {
		t.Errorf("there are %+v (%v)", threads, err)
	}
}
