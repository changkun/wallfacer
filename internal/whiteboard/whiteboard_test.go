// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package whiteboard_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/whiteboard"
)

func names(t *testing.T, f whiteboard.Folder) []string {
	t.Helper()
	all, err := f.List()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range all {
		names = append(names, d.Name)
	}
	return names
}

func want(t *testing.T, f whiteboard.Folder, of ...string) {
	t.Helper()
	got := names(t, f)
	slices.Sort(got)
	if !slices.Equal(got, of) {
		t.Errorf("the drawings are %q, want %q", got, of)
	}
}

// draw puts something into a drawing, as at a time.
func draw(t *testing.T, f whiteboard.Folder, id string, at time.Time) {
	t.Helper()
	file, err := f.File(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte("{}"), 0o644), os.Chtimes(file, at, at)); err != nil {
		t.Fatal(err)
	}
}

func create(t *testing.T, f whiteboard.Folder, name string) whiteboard.Drawing {
	t.Helper()
	d, err := f.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestThereIsAlwaysADrawing(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	want(t, f, "Drawing 1")
	// It does not go when another one is made, although nobody has drawn in it.
	second := create(t, f, "")
	want(t, f, "Drawing 1", "Drawing 2")
	if err := errors.Join(f.Delete(whiteboard.First), f.Delete(second.ID)); err != nil {
		t.Fatal(err)
	}
	want(t, f, "Drawing 1")
	if err := f.Delete(whiteboard.First); err != nil {
		t.Errorf("a drawing without a file cannot be deleted: %v", err)
	}
}

func TestNumbersAreNotUsedTwice(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	create(t, f, "")
	third := create(t, f, " Drawing 4 ")
	if third.Name != "Drawing 4" {
		t.Errorf("the name is %q", third.Name)
	}
	if next := create(t, f, ""); next.Name != "Drawing 5" {
		t.Errorf("the next one is %q, want the first number that is free", next.Name)
	}
}

func TestTheLastChangedIsFirst(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	a, b := create(t, f, "A"), create(t, f, "B")
	now := time.Now()
	draw(t, f, a.ID, now.Add(time.Hour))
	draw(t, f, b.ID, now.Add(2*time.Hour))
	if got := names(t, f); !slices.Equal(got, []string{"B", "A", "Drawing 1"}) {
		t.Errorf("the order is %q", got)
	}
}

func TestRename(t *testing.T) {
	f := whiteboard.Of(t.TempDir())
	d, err := f.Rename(whiteboard.First, " The parts ")
	if err != nil || d.Name != "The parts" || d.Changed.IsZero() {
		t.Fatalf("Rename = %+v, %v", d, err)
	}
	again, err := f.Rename(whiteboard.First, "Parts")
	if err != nil || !again.Changed.Equal(d.Changed) {
		t.Errorf("a new name changed when it was made: %+v, %v", again, err)
	}
	want(t, f, "Parts")
	for _, bad := range []string{"", "  ", "a\nb", strings.Repeat("ü", 101)} {
		if _, err := f.Rename(whiteboard.First, bad); !errors.Is(err, whiteboard.ErrName) {
			t.Errorf("the name %q gives %v", bad, err)
		}
	}
	if _, err := f.Create("a\nb"); !errors.Is(err, whiteboard.ErrName) {
		t.Errorf("a new drawing with two lines as its name gives %v", err)
	}
}

func TestADrawingThatIsNotThere(t *testing.T) {
	data := t.TempDir()
	f := whiteboard.Of(data)
	create(t, f, "")
	if err := os.WriteFile(filepath.Join(data, "secret"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", ".", "..", "other", "../secret", "../whiteboards/first"} {
		_, file := f.File(id)
		_, rename := f.Rename(id, "New")
		for _, err := range []error{file, rename, f.Delete(id)} {
			if !errors.Is(err, whiteboard.ErrNotFound) {
				t.Errorf("%q gives %v", id, err)
			}
		}
	}
	want(t, f, "Drawing 1", "Drawing 2")
}

// A name that somebody has damaged does not hide what was drawn, and can be given again.
func TestANameThatCannotBeRead(t *testing.T) {
	data := t.TempDir()
	f := whiteboard.Of(data)
	d := create(t, f, "Parts")
	if err := os.WriteFile(filepath.Join(data, "whiteboards", d.ID, "about.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, f, "Drawing 1", "Drawing 1")
	if _, err := f.Rename(d.ID, "Parts"); err != nil {
		t.Fatal(err)
	}
	want(t, f, "Drawing 1", "Parts")
}

func TestAFolderThatCannotBeUsed(t *testing.T) {
	data := t.TempDir()
	f := whiteboard.Of(data)
	if err := os.WriteFile(filepath.Join(data, "whiteboards"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, list := f.List()
	_, create := f.Create("")
	_, rename := f.Rename(whiteboard.First, "New")
	_, file := f.File(whiteboard.First)
	for _, err := range []error{list, create, rename, file, f.Delete(whiteboard.First)} {
		if err == nil || errors.Is(err, whiteboard.ErrNotFound) {
			t.Errorf("a file in the place of the folder gives %v", err)
		}
	}
}
