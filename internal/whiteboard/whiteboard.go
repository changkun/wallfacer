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
	// Beside is the ID of the drawing whose other version this one is: an agent or another
	// window had changed that one, too.
	Beside string `json:"beside,omitempty"`
}

// about is what is kept beside the scene.
type about struct {
	Name    string    `json:"name"`
	Created time.Time `json:"created,omitzero"`
	Beside  string    `json:"beside,omitempty"`
}

// A Folder has the drawings of one workspace. Two of the same folder may be used at once.
type Folder struct{ dir string }

// Of returns the drawings of the workspace whose data are in the folder data.
func Of(data string) Folder { return Folder{filepath.Join(data, "whiteboards")} }

// changing makes looking for a free name and taking it one step, and so it does with looking at
// a scene and replacing it.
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
	d.Name, d.Changed, d.Beside = cmp.Or(is.Name, d.Name), is.Created, is.Beside
	if info, err := os.Stat(f.scene(id)); err == nil {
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
	if name == "" {
		name = numbered(all)
	}
	return f.add(all, about{Name: name}, nil)
}

// numbered is a name for a drawing that nobody has given one.
func numbered(all []Drawing) string {
	for i := len(all) + 1; ; i++ {
		name := fmt.Sprintf("Drawing %d", i)
		if !slices.ContainsFunc(all, func(d Drawing) bool { return d.Name == name }) {
			return name
		}
	}
}

// SaveBeside saves the other version of a drawing as one of its own, called "Sign-in 2" beside
// "Sign-in", so that a person loses nothing when somebody else has changed the drawing, too. When
// one beside it already has what this version goes on from, it is replaced: a person who draws
// while an agent answers has saved a part of it before the answer comes, and see Copy.Take.
func (f Folder) SaveBeside(id string, scene []byte, goesOnFrom func(scene []byte) bool) (Drawing, error) {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.List()
	if err != nil {
		return Drawing{}, err
	}
	for _, d := range all {
		if d.Beside != id {
			continue
		}
		before, err := f.drawn(d.ID)
		if err != nil {
			return Drawing{}, fmt.Errorf("read the drawing %s: %w", d.ID, err)
		}
		if goesOnFrom(before) {
			return d, wholefile.Write(f.scene(d.ID), scene, 0o644)
		}
	}
	return f.saveBeside(id, scene)
}

func (f Folder) saveBeside(id string, scene []byte) (Drawing, error) {
	all, err := f.List()
	if err != nil {
		return Drawing{}, err
	}
	i := slices.IndexFunc(all, func(d Drawing) bool { return d.ID == id })
	if i < 0 {
		return Drawing{}, ErrNotFound
	}
	name := []rune(all[i].Name)
	name = name[:min(len(name), longestName-5)] // there is room for the number
	for n := 2; ; n++ {
		beside := fmt.Sprintf("%s %d", string(name), n)
		if !slices.ContainsFunc(all, func(d Drawing) bool { return d.Name == beside }) {
			return f.add(all, about{Name: beside, Beside: id}, scene)
		}
	}
}

// add makes a drawing beside all others, with a scene unless that is nil.
func (f Folder) add(all []Drawing, is about, scene []byte) (Drawing, error) {
	// The one that is there without a file is there no more once another one has one.
	if len(all) > 0 && all[0].Changed.IsZero() {
		if err := f.keep(all[0].ID, all[0].Name); err != nil {
			return Drawing{}, err
		}
	}
	id := uuid.NewString()[:8]
	err := f.write(id, is)
	if err == nil && scene != nil {
		err = wholefile.Write(f.scene(id), scene, 0o644)
	}
	if err != nil {
		return Drawing{}, errors.Join(err, os.RemoveAll(filepath.Join(f.dir, id)))
	}
	return f.describe(id), nil
}

func (f Folder) scene(id string) string { return filepath.Join(f.dir, id, sceneFile) }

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
	if err != nil {
		is = about{} // what cannot be read is written anew
	}
	is.Name = name
	return f.write(id, is)
}

func (f Folder) write(id string, is about) error {
	if is.Created.IsZero() {
		is.Created = time.Now().Truncate(time.Second)
	}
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
	return f.scene(id), nil
}

// Save has write replace the scene of a drawing, while nothing else changes a drawing.
func (f Folder) Save(id string, write func(file string) error) error {
	changing.Lock()
	defer changing.Unlock()
	file, err := f.File(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("make a place for the drawing %s: %w", id, err)
	}
	return write(file)
}
