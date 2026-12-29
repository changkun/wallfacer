// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package whiteboard keeps the drawings of a workspace. Each has a folder of its own with
// the drawing, in the form in which Excalidraw writes and opens a file, and its name.
package whiteboard

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// The files of a drawing.
const (
	sceneFile = "drawing.excalidraw"
	aboutFile = "about.json"
)

// First is the drawing of a workspace that has no other. It is there without a file, so
// that a person can draw at once.
const First = "first"

// longestName is how many letters a name can have.
const longestName = 100

var (
	// ErrNotFound is the answer for a drawing that is not there.
	ErrNotFound = errors.New("there is no such drawing")
	// ErrName is a name that is too long or has several lines.
	ErrName = errors.New("this cannot be the name of a drawing")
)

// Drawing is what a list says about one.
//
//ts:export Drawing
type Drawing struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Changed is when something was last drawn, or when it was made.
	Changed time.Time `json:"changed,omitzero"`
}

// about is what is kept beside the scene.
type about struct {
	Name    string    `json:"name"`
	Created time.Time `json:"created,omitzero"`
}

// A Folder has the drawings of one workspace. Two of the same folder may be used at once.
type Folder struct{ dir string }

// Of returns the drawings of the workspace whose data are in the folder data.
func Of(data string) Folder { return Folder{filepath.Join(data, "whiteboards")} }

// Dir is where the drawings are, as a whole path: an agent works in another folder than this
// program. The folder need not exist.
func (f Folder) Dir() string {
	dir, err := filepath.Abs(f.dir)
	if err != nil {
		logger.Store.Warn("the folder of the drawings has no whole path", "folder", f.dir, "error", err)
		return f.dir
	}
	return dir
}

// Make makes the folder. A program with a sandbox lets its agent write only into one that is
// there.
func (f Folder) Make() error {
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fmt.Errorf("make the folder of the drawings: %w", err)
	}
	return nil
}

// Tell says to an agent how it changes what the person draws. The person gets a picture of a
// drawing and never the file, so the console asks for a change by the name.
func (f Folder) Tell() string {
	return fmt.Sprintf("The person draws on a whiteboard. Its drawings are in %s, each in a folder with %s, a file of Excalidraw in JSON, and %s, which has its name; while the folder is empty, the only one belongs into the folder `%s`. "+
		"Change this file only when the person asks you to change or to make a drawing. Keep every element that need not change as it is, and count up the `version` of each one that you change. "+
		"A text in a shape is an element of its own: its `containerId` names the shape, whose `boundElements` names it, and so do the ends of an arrow with `startBinding` and `endBinding`. "+
		"Make sure that the file is valid JSON at the end. The person sees the change when you have answered, so do not describe the file.",
		f.Dir(), sceneFile, aboutFile, First)
}

// changing makes looking for a free name and taking it one step.
var changing sync.Mutex

// List returns the drawings, the one that was changed last first. There is always one.
func (f Folder) List() ([]Drawing, error) {
	entries, err := folderlist.Read(f.dir)
	if err != nil {
		return nil, fmt.Errorf("list the drawings: %w", err)
	}
	drawings := []Drawing{}
	for _, e := range entries {
		if e.IsDir() && e.Name()[0] != '.' {
			drawings = append(drawings, f.describe(e.Name()))
		}
	}
	if len(drawings) == 0 {
		return []Drawing{{ID: First, Name: "Drawing 1"}}, nil
	}
	slices.SortFunc(drawings, func(a, b Drawing) int { return cmp.Or(b.Changed.Compare(a.Changed), cmp.Compare(a.ID, b.ID)) })
	return drawings, nil
}

// describe says what a list says about the drawing in a folder. One without a name that can
// be read is shown all the same: what was drawn is still there.
func (f Folder) describe(id string) Drawing {
	d := Drawing{ID: id, Name: "Drawing 1"}
	is, err := f.about(id)
	if err != nil {
		logger.Store.Warn("a drawing has no name that can be read", "drawing", id, "error", err)
	}
	d.Name, d.Changed = cmp.Or(is.Name, d.Name), is.Created
	if info, err := os.Stat(filepath.Join(f.dir, id, sceneFile)); err == nil {
		d.Changed = info.ModTime()
	}
	return d
}

func (f Folder) about(id string) (about, error) {
	raw, err := wholefile.Read(filepath.Join(f.dir, id, aboutFile))
	if errors.Is(err, fs.ErrNotExist) {
		return about{}, nil
	}
	var is about
	if err == nil {
		err = json.Unmarshal(raw, &is, jsonopt.Read)
	}
	return is, err
}

func (f Folder) find(id string) (Drawing, error) {
	all, err := f.List()
	if err != nil {
		return Drawing{}, err
	}
	i := slices.IndexFunc(all, func(d Drawing) bool { return d.ID == id })
	if i < 0 {
		return Drawing{}, ErrNotFound
	}
	return all[i], nil
}

// Create makes an empty drawing. Without a name it gets the next free number.
func (f Folder) Create(name string) (Drawing, error) {
	changing.Lock()
	defer changing.Unlock()
	name, err := clean(name)
	if err != nil {
		return Drawing{}, err
	}
	all, err := f.List()
	if err != nil {
		return Drawing{}, err
	}
	// The one that is there without a file is there no more once another one has one.
	if all[0].Changed.IsZero() {
		if err := f.keep(all[0].ID, all[0].Name); err != nil {
			return Drawing{}, err
		}
	}
	for i := len(all) + 1; name == ""; i++ {
		numbered := fmt.Sprintf("Drawing %d", i)
		if !slices.ContainsFunc(all, func(d Drawing) bool { return d.Name == numbered }) {
			name = numbered
		}
	}
	id := uuid.NewString()[:8]
	if err := f.keep(id, name); err != nil {
		return Drawing{}, err
	}
	return f.describe(id), nil
}

// Rename gives a drawing another name.
func (f Folder) Rename(id, name string) (Drawing, error) {
	changing.Lock()
	defer changing.Unlock()
	if _, err := f.find(id); err != nil {
		return Drawing{}, err
	}
	name, err := clean(name)
	if err != nil || name == "" {
		return Drawing{}, ErrName
	}
	if err := f.keep(id, name); err != nil {
		return Drawing{}, err
	}
	return f.describe(id), nil
}

// clean takes the spaces around a name away.
func clean(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > longestName || strings.ContainsAny(name, "\r\n") {
		return "", ErrName
	}
	return name, nil
}

// keep writes the name of a drawing, and makes its folder when there is none.
func (f Folder) keep(id, name string) error {
	is, err := f.about(id)
	if err != nil || is.Created.IsZero() {
		is.Created = time.Now().Truncate(time.Second)
	}
	is.Name = name
	dir := filepath.Join(f.dir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("make a place for the drawing %s: %w", id, err)
	}
	if err := wholefile.WriteJSON(filepath.Join(dir, aboutFile), is, 0o644); err != nil {
		return fmt.Errorf("keep the name of the drawing %s: %w", id, err)
	}
	return nil
}

// Delete removes a drawing with everything in it.
func (f Folder) Delete(id string) error {
	changing.Lock()
	defer changing.Unlock()
	if _, err := f.find(id); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(f.dir, id)); err != nil {
		return fmt.Errorf("delete the drawing %s: %w", id, err)
	}
	return nil
}

// File returns where the scene of a drawing is, or will be: nothing was drawn when there is
// no such file.
func (f Folder) File(id string) (string, error) {
	if _, err := f.find(id); err != nil {
		return "", err
	}
	return filepath.Join(f.dir, id, sceneFile), nil
}
