// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk_test

import (
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// file is one that waits on the computer for the text that names it.
func (c *computer) file(name, content string) attachment.Source {
	c.t.Helper()
	waiting := attachment.WaitingIn(c.tasks.DataDir())
	f, err := waiting.Keep(name, strings.NewReader(content))
	c.ok(err)
	source, err := waiting.Find(f.ID)
	c.ok(err)
	return source
}

func with(files ...attachment.Source) func(*store.TaskCreateOptions) {
	return func(o *store.TaskCreateOptions) { o.Files = files }
}

// reads returns the content of the files that the agent of a task finds, in their order.
func (c *computer) reads(t *store.Task) []string {
	c.t.Helper()
	var all []string
	for _, f := range t.Files {
		in, err := c.tasks.FilesOf(t.ID).Source(f).Open()
		c.ok(err)
		content, err := io.ReadAll(in)
		c.ok(errors.Join(err, in.Close()))
		all = append(all, string(content))
	}
	return all
}

func (c *computer) wantReads(prompt string, want ...string) {
	c.t.Helper()
	if got := c.reads(c.has(prompt)); !slices.Equal(got, want) {
		c.t.Errorf("the agent of %q finds %q, want %q", prompt, got, want)
	}
}

// named returns the files that the text on the board names, and which of them are missing.
func (c *computer) named(title string) (names, missing []string) {
	c.t.Helper()
	d, err := c.at.Task(c.t.Context(), c.Board(), c.card(title).ID)
	c.ok(err)
	for _, f := range d.Wrote.Files {
		names = append(names, f.Name)
		if f.Missing {
			missing = append(missing, f.Name)
		}
	}
	return names, missing
}

// passes has a task of one go on at the other.
func passes(title string, from, to *computer) {
	from.t.Helper()
	from.own(from.card(title), teamboard.OwnerChange{Do: teamboard.GiveBack})
	from.sync()
	to.sync()
	to.own(to.card(title), teamboard.OwnerChange{Do: teamboard.Take})
	to.sync()
}

func (c *computer) hasFiles(id uuid.UUID, files ...attachment.Source) {
	c.t.Helper()
	c.ok(c.tasks.EditTask(c.t.Context(), id, store.TaskEdit{Files: &files}))
}

func (c *computer) filesOf(prompt string) []attachment.Source {
	var files []attachment.Source
	t := c.has(prompt)
	for _, f := range t.Files {
		files = append(files, c.tasks.FilesOf(t.ID).Source(f))
	}
	return files
}

func TestTheFilesOfATaskGoWithIt(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work", with(o.hers.file("a.png", "first"), o.hers.file("a.png", "second")))
	o.hers.sync()
	passes("Work", o.hers, o.his)
	o.his.wantReads("Work", "first", "second")

	// He takes one off and puts another one on, and gives it back.
	o.his.hasFiles(o.his.has("Work").ID, o.his.filesOf("Work")[1], o.his.file("plan.txt", "third"))
	o.his.sync()
	passes("Work", o.his, o.hers)
	o.hers.wantReads("Work", "second", "third")
	if got := o.hers.has("Work"); got.ID != mine.ID || got.Shared.ChangedBy != o.bob.ID {
		t.Errorf("she is not told that it has other files: %+v", got.Shared)
	}
}

// The same file is added here and another one there. Neither is lost.
func TestFilesFromBothSides(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work", with(o.hers.file("old.txt", "old")))
	o.hers.sync()
	o.his.sync()

	theirs := o.his.file("his.txt", "his")
	given := teamboard.File{File: theirs.File}
	k := o.his.card("Work")
	o.his.ok(o.his.GiveFiles(t.Context(), k.ID, []teamboard.File{given}))
	_, err := o.his.at.Edit(t.Context(), o.his.Board(), k.ID, teamboard.TextChange{Text: teamboard.Text{Text: "Work", Files: []teamboard.File{given}}, Version: k.Version})
	o.his.ok(err)
	o.hers.hasFiles(mine.ID, append(o.hers.filesOf("Work"), o.hers.file("hers.txt", "hers"))...)
	o.hers.sync()
	o.hers.wantReads("Work", "his", "hers")
	o.hers.sync()
	o.his.sync()
	if names, missing := o.his.named("Work"); !slices.Equal(names, []string{"his.txt", "hers.txt"}) || len(missing) != 0 {
		t.Errorf("the board names %v without %v", names, missing)
	}
}

// Two files of one name have other names in the folder of a task. That is no change of the text.
func TestFilesOfOneName(t *testing.T) {
	o := newOffice(t)
	o.hers.write("Work", with(o.hers.file("a.png", "hers")))
	o.hers.sync()
	o.his.sync()
	k := o.his.card("Work")
	d, err := o.his.at.Task(t.Context(), o.his.Board(), k.ID)
	o.his.ok(err)
	d.Wrote.Files = append(d.Wrote.Files, teamboard.File{File: o.his.file("a.png", "his").File})
	o.his.ok(o.his.GiveFiles(t.Context(), k.ID, d.Wrote.Files))
	k, err = o.his.at.Edit(t.Context(), o.his.Board(), k.ID, teamboard.TextChange{Text: d.Wrote, Version: k.Version})
	o.his.ok(err)
	o.hers.sync()
	o.hers.sync()
	o.hers.wantReads("Work", "hers", "his")
	if now := o.hers.card("Work"); now.Version != k.Version {
		t.Errorf("she has changed the text: %+v", now)
	}
}

// Where a task belongs, and how it is tagged, says nothing to its agent.
func TestAChangeThatTheAgentDoesNotRead(t *testing.T) {
	o := newOffice(t)
	file := o.hers.file("a.png", "first")
	o.hers.write("Work", with(file))
	o.hers.sync()
	o.his.sync()
	k := o.his.card("Work")
	d, err := o.his.at.Task(t.Context(), o.his.Board(), k.ID)
	o.his.ok(err)
	d.Wrote.Tags = []string{"ui"}
	_, err = o.his.at.Edit(t.Context(), o.his.Board(), k.ID, teamboard.TextChange{Text: d.Wrote, Version: k.Version})
	o.his.ok(err)
	o.hers.sync()
	if got := o.hers.has("Work"); !slices.Equal(got.Tags, []string{"ui"}) || got.Shared.ChangedBy != "" {
		t.Errorf("she has to look at %+v", got)
	}
}

// A file that cannot be read is named all the same, so that the others know of it.
func TestAFileThatIsNotOnTheBoard(t *testing.T) {
	o := newOffice(t)
	mine := o.hers.write("Work", with(o.hers.file("a.txt", "one"), o.hers.file("b.txt", "two")))
	lost := mine.Files[0]
	o.hers.ok(o.hers.tasks.FilesOf(mine.ID).Remove(mine.Files[:1]))
	o.hers.sync()
	if names, missing := o.hers.named("Work"); !slices.Equal(names, []string{"a.txt", "b.txt"}) || !slices.Equal(missing, []string{"a.txt"}) {
		t.Errorf("the board names %v without %v", names, missing)
	}
	if has := o.hers.has("Work").Shared.Files; !maps.Equal(has, map[string]bool{lost.ID.String(): false, mine.Files[1].ID.String(): true}) {
		t.Errorf("she is told that the board has %v", has)
	}
	o.his.sync()
	if _, err := o.his.File(t.Context(), lost.ID); !errors.Is(err, attachment.ErrGone) {
		t.Errorf("err = %v", err)
	}
	if f, err := o.his.File(t.Context(), mine.Files[1].ID); err != nil || f.Name != "b.txt" {
		t.Errorf("the other one is %+v, %v", f, err)
	}

	// Whoever has it next keeps its name in the text.
	passes("Work", o.hers, o.his)
	o.his.wantReads("Work", "two")
	other := "Other work"
	o.his.ok(o.his.tasks.EditTask(t.Context(), o.his.has("Work").ID, store.TaskEdit{Prompt: &other}))
	o.his.sync()
	if names, missing := o.his.named("Other work"); !slices.Equal(names, []string{"b.txt", "a.txt"}) || !slices.Equal(missing, []string{"a.txt"}) {
		t.Errorf("the board names %v without %v", names, missing)
	}
}

// Without the server the task waits with its files, so that nobody sees it without them.
func TestFilesWaitForTheServer(t *testing.T) {
	o := newOffice(t)
	o.hers.sync()
	o.hers.write("Work", with(o.hers.file("a.txt", "one")))
	o.Down(true)
	if err := o.hers.Sync(t.Context(), true); err == nil {
		t.Error("there is no server")
	}
	if _, err := o.hers.File(t.Context(), uuid.New()); err == nil || errors.Is(err, attachment.ErrGone) {
		t.Errorf("err = %v", err)
	}
	o.Down(false)
	o.hers.sync()
	if names, missing := o.hers.named("Work"); !slices.Equal(names, []string{"a.txt"}) || len(missing) != 0 {
		t.Errorf("the board names %v without %v", names, missing)
	}
}
