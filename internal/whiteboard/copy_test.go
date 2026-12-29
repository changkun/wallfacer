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
