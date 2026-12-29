// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package whiteboard_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/whiteboard"
)

const (
	before = `{"elements":[{"id":"box"}]}`
	mine   = `{"elements":[{"id":"box"},{"id":"mine"}]}`
	theirs = `{"elements":[{"id":"box"},{"id":"theirs"}]}`
)

// person writes the scene of a drawing as the console does.
func person(t *testing.T, f whiteboard.Folder, id, scene string) {
	t.Helper()
	if err := f.Save(id, func(file string) error { return os.WriteFile(file, []byte(scene), 0o644) }); err != nil {
		t.Fatal(err)
	}
}

// agent writes a file of a drawing in the copy that it has.
func agent(t *testing.T, c *whiteboard.Copy, id, file, text string) {
	t.Helper()
	path := filepath.Join(c.Dir(), id, file)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func scene(t *testing.T, f whiteboard.Folder, id string) string {
	t.Helper()
	file, err := f.File(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func begin(t *testing.T, f whiteboard.Folder) *whiteboard.Copy {
	t.Helper()
	c := f.CopyFor("chat")
	if err := c.Make(); err != nil {
		t.Fatal(err)
	}
	return c
}

func take(t *testing.T, c *whiteboard.Copy) whiteboard.Taken {
	t.Helper()
	taken, err := c.Take()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy is still there: %v", err)
	}
	return taken
}

func TestAnAgentChangesADrawing(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	person(t, f, d.ID, before)
	c := begin(t, f)
	agent(t, c, d.ID, "drawing.excalidraw", theirs)
	if got := scene(t, f, d.ID); got != before {
		t.Errorf("the person has %s before the agent has answered", got)
	}
	if taken := take(t, c); len(taken.Beside)+len(taken.Broken) != 0 {
		t.Errorf("Take = %+v, want nothing to tell", taken)
	}
	if got := scene(t, f, d.ID); got != theirs {
		t.Errorf("the drawing is %s, want that of the agent", got)
	}
	want(t, f, "Drawing 1", "Sign-in")
}

// What a person draws while an agent works on the same drawing is kept beside it, each time.
func TestNothingThatAPersonDrawsIsLost(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	for i, name := range []string{"Sign-in 2", "Sign-in 3"} {
		person(t, f, d.ID, before)
		c := begin(t, f)
		agent(t, c, d.ID, "drawing.excalidraw", theirs)
		person(t, f, d.ID, mine)
		taken := take(t, c)
		if len(taken.Beside) != 1 || taken.Beside[0] != (whiteboard.Beside{Name: "Sign-in", Saved: name}) {
			t.Errorf("Take = %+v, want %q beside the drawing", taken, name)
		}
		if got := scene(t, f, d.ID); got != theirs {
			t.Errorf("the drawing is %s, want that of the agent", got)
		}
		all, err := f.List()
		if err != nil || len(all) != 3+i {
			t.Fatalf("the drawings are %+v, %v", all, err)
		}
		for _, other := range all {
			if other.Name == name && (other.Beside != d.ID || scene(t, f, other.ID) != mine) {
				t.Errorf("%+v has %s, want what the person drew", other, scene(t, f, other.ID))
			}
		}
	}
}

// The person drew in a drawing that the agent has only read.
func TestAnAgentThatChangesNothing(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	person(t, f, d.ID, before)
	c := begin(t, f)
	person(t, f, d.ID, mine)
	if taken := take(t, c); len(taken.Beside) != 0 || scene(t, f, d.ID) != mine {
		t.Errorf("Take = %+v, and the drawing is %s", taken, scene(t, f, d.ID))
	}
	// Without an agent there is nothing to take.
	if taken, err := f.CopyFor("other").Take(); err != nil || len(taken.Beside) != 0 {
		t.Errorf("Take = %+v, %v", taken, err)
	}
}

func TestAnAgentThatBreaksADrawing(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	for _, broken := range []string{`{"elements":[`, `{}`, `[]`, ``} {
		person(t, f, d.ID, before)
		c := begin(t, f)
		agent(t, c, d.ID, "drawing.excalidraw", broken)
		if taken := take(t, c); len(taken.Broken) != 1 || taken.Broken[0] != "Sign-in" || scene(t, f, d.ID) != before {
			t.Errorf("after %q Take = %+v, and the drawing is %s", broken, taken, scene(t, f, d.ID))
		}
	}
}

func TestAnAgentMakesADrawing(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	c := begin(t, f)
	agent(t, c, "parts", "drawing.excalidraw", theirs)
	agent(t, c, "parts", "about.json", `{"name":"The parts"}`)
	agent(t, c, "long", "drawing.excalidraw", theirs)
	agent(t, c, "long", "about.json", `{"name":"`+strings.Repeat("a", 200)+`"}`)
	agent(t, c, "empty", "about.json", `{"name":"Nothing in it"}`)
	take(t, c)
	want(t, f, "Drawing 1", "Drawing 2", "The parts")
}

func TestADrawingThatWasDeletedMeanwhile(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	person(t, f, d.ID, before)
	c := begin(t, f)
	agent(t, c, d.ID, "drawing.excalidraw", theirs)
	if err := f.Delete(d.ID); err != nil {
		t.Fatal(err)
	}
	take(t, c)
	want(t, f, "Drawing 1")
}

func TestANameHasRoomForItsNumber(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, strings.Repeat("ü", 100))
	another := func([]byte) bool { return false }
	beside, err := f.SaveBeside(d.ID, []byte(mine), another)
	if err != nil || beside.Name != strings.Repeat("ü", 95)+" 2" {
		t.Errorf("SaveBeside = %+v, %v", beside, err)
	}
	if _, err := f.Rename(beside.ID, beside.Name); err != nil {
		t.Errorf("the name cannot be given by hand: %v", err)
	}
	if _, err := f.SaveBeside("other", nil, another); !errors.Is(err, whiteboard.ErrNotFound) {
		t.Errorf("beside a drawing that is not there: %v", err)
	}
}

// The console asks for a change by the name of the drawing, so an agent hears here where it is.
func TestCopy_TellsWhereTheDrawingsAre(t *testing.T) {
	c := whiteboard.Of(t.TempDir()).CopyFor("chat")
	for _, part := range []string{c.Dir(), "drawing.excalidraw", "about.json"} {
		if !strings.Contains(c.Tell(), part) {
			t.Errorf("Tell does not name %s: %s", part, c.Tell())
		}
	}
}

// unreadable puts a folder where a drawing has its scene.
func unreadable(t *testing.T, dir, id string) {
	t.Helper()
	file := filepath.Join(dir, id, "drawing.excalidraw")
	if err := errors.Join(os.RemoveAll(file), os.MkdirAll(file, 0o755)); err != nil {
		t.Fatal(err)
	}
}

func TestCopy_NoAgentBeginsWithoutADrawingThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	f := whiteboard.Of(dir)
	d := create(t, f, "Sign-in")
	file, err := f.File(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	unreadable(t, filepath.Dir(filepath.Dir(file)), d.ID)
	if err := f.CopyFor("chat").Make(); err == nil || !strings.Contains(err.Error(), d.ID) {
		t.Errorf("Make = %v, want the drawing that cannot be read", err)
	}
}

// What an agent has drawn is not removed while it is not with the person.
func TestCopy_StaysWhenADrawingCannotBeTaken(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	first, second := create(t, f, "Sign-in"), create(t, f, "Sign-out")
	person(t, f, first.ID, before)
	person(t, f, second.ID, before)
	c := begin(t, f)
	unreadable(t, c.Dir(), first.ID)
	agent(t, c, second.ID, "drawing.excalidraw", theirs)
	if _, err := c.Take(); err == nil || !strings.Contains(err.Error(), first.ID) {
		t.Errorf("Take = %v, want the drawing that cannot be read", err)
	}
	if got := scene(t, f, first.ID); got != before {
		t.Errorf("the person has %s, want the drawing as it was", got)
	}
	if got := scene(t, f, second.ID); got != theirs {
		t.Errorf("the other drawing is %s, want that of the agent", got)
	}
	if _, err := os.Stat(c.Dir()); err != nil {
		t.Errorf("the copy: %v, want it there", err)
	}
}

func TestCopy_StaysWhenTheDrawingOfThePersonCannotBeRead(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d := create(t, f, "Sign-in")
	person(t, f, d.ID, before)
	c := begin(t, f)
	agent(t, c, d.ID, "drawing.excalidraw", theirs)
	file, err := f.File(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	unreadable(t, filepath.Dir(filepath.Dir(file)), d.ID)
	if _, err := c.Take(); err == nil || !strings.Contains(err.Error(), d.ID) {
		t.Errorf("Take = %v, want the drawing that cannot be read", err)
	}
	if _, err := os.Stat(c.Dir()); err != nil {
		t.Errorf("the copy: %v, want it there", err)
	}
}

// Where the drawings cannot be read, nothing says that there are none, and nothing is written.
func TestFolder_WhenItCannotBeRead(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "whiteboards"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := whiteboard.Of(data)
	for name, do := range map[string]func() error{
		"list":   func() error { _, err := f.List(); return err },
		"create": func() error { _, err := f.Create("Sign-in"); return err },
		"rename": func() error { _, err := f.Rename(whiteboard.First, "Sign-in"); return err },
		"delete": func() error { return f.Delete(whiteboard.First) },
		"file":   func() error { _, err := f.File(whiteboard.First); return err },
		"save":   func() error { return f.Save(whiteboard.First, func(string) error { return nil }) },
		"save beside": func() error {
			_, err := f.SaveBeside(whiteboard.First, nil, func([]byte) bool { return false })
			return err
		},
		"copy": func() error { return f.CopyFor("chat").Make() },
	} {
		if err := do(); err == nil || !strings.Contains(err.Error(), "is not a folder") {
			t.Errorf("%s = %v, want that there is no folder", name, err)
		}
	}
}
