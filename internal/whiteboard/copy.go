// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package whiteboard

import (
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A Copy has the drawings of a workspace for the agent of one chat. An agent reads a drawing,
// thinks, and writes the whole of it: in the file of the person that would remove what the person
// has drawn meanwhile, and nobody could tell it from what the agent meant to remove. So the agent
// gets files of its own, and Take brings back what it has changed.
type Copy struct {
	of    Folder
	dir   string
	began map[string][sha256.Size]byte // of the scenes, as the agent got them
}

// Taken is what became of the drawings that an agent had.
type Taken struct {
	// Beside are the drawings of the person that were saved beside those of the agent.
	Beside []Beside
	// Broken are the names of the drawings that nothing could open as the agent has left them.
	// The person still has them as they were.
	Broken []string
}

// Beside is a drawing that the person and the agent have changed at the same time. The agent's
// version keeps the name.
type Beside struct{ Name, Saved string }

// CopyFor returns the drawings for the agent of a chat. They are at the same place for each of its
// messages, because an agent is told only once where that is.
func (f Folder) CopyFor(chat string) *Copy {
	return &Copy{of: f, dir: filepath.Join(f.dir+"-of-agents", chat)}
}

// Dir is where the copy is, as a whole path: an agent works in another folder than this program.
func (c *Copy) Dir() string {
	dir, err := filepath.Abs(c.dir)
	if err != nil {
		logger.Store.Warn("the drawings for an agent have no whole path", "folder", c.dir, "error", err)
		return c.dir
	}
	return dir
}

// Tell says to an agent how it changes what the person draws. The person gets a picture of a
// drawing and never the file, so the console asks for a change by the name.
func (c *Copy) Tell() string {
	return fmt.Sprintf("The person draws on a whiteboard. While you answer, its drawings are in %s, each in a folder with %s, which has its name, and %s, a file of Excalidraw in JSON; without that file nothing is drawn yet. "+
		"Change a drawing only when the person asks you to, and make a new folder with both files for a new one. Keep every element that need not change as it is, and count up the `version` of each one that you change. "+
		"A text in a shape is an element of its own: its `containerId` names the shape, whose `boundElements` names it, and so do the ends of an arrow with `startBinding` and `endBinding`. "+
		"Make sure that the file is valid JSON at the end. The person sees the change when you have answered, so do not describe the file.",
		c.Dir(), aboutFile, sceneFile)
}

// Make copies the drawings as they are now, before the agent begins.
func (c *Copy) Make() error {
	changing.Lock()
	defer changing.Unlock()
	if err := os.RemoveAll(c.dir); err != nil {
		return fmt.Errorf("remove the drawings of an earlier answer: %w", err)
	}
	all, err := c.of.List()
	if err != nil {
		return err
	}
	c.began = map[string][sha256.Size]byte{}
	for _, d := range all {
		scene, err := c.of.drawn(d.ID)
		if err != nil {
			return fmt.Errorf("copy the drawing %s for an agent: %w", d.ID, err)
		}
		to := Folder{c.dir}
		if err := to.write(d.ID, about{Name: d.Name, Created: d.Changed}); err != nil {
			return err
		}
		if scene != nil {
			if err := wholefile.Write(to.scene(d.ID), scene, 0o644); err != nil {
				return fmt.Errorf("copy the drawing %s for an agent: %w", d.ID, err)
			}
		}
		c.began[d.ID] = sha256.Sum256(scene)
	}
	return nil
}

// Take gives the person what the agent has changed, and removes the copy. Where the person has
// drawn in the same drawing since, both versions are kept.
func (c *Copy) Take() (Taken, error) {
	var taken Taken
	if c.began == nil { // the agent had none
		return taken, nil
	}
	changing.Lock()
	defer changing.Unlock()
	entries, err := folderlist.Read(c.dir)
	if err != nil {
		return taken, fmt.Errorf("list the drawings of an agent: %w", err)
	}
	var errs []error
	for _, e := range entries {
		if e.IsDir() && e.Name()[0] != '.' {
			if err := c.take(e.Name(), &taken); err != nil {
				errs = append(errs, fmt.Errorf("take over the drawing %s of an agent: %w", e.Name(), err))
			}
		}
	}
	if len(errs) > 0 {
		return taken, errors.Join(errs...) // what the agent has drawn stays where it is
	}
	if err := os.RemoveAll(c.dir); err != nil {
		return taken, fmt.Errorf("remove the drawings of an agent: %w", err)
	}
	return taken, nil
}

func (c *Copy) take(id string, taken *Taken) error {
	theirs := Folder{c.dir}
	scene, err := theirs.drawn(id)
	began, had := c.began[id]
	if err != nil || scene == nil || sha256.Sum256(scene) == began {
		return err
	}
	name := theirs.describe(id).Name
	switch {
	case !isScene(scene):
		taken.Broken = append(taken.Broken, name)
		return nil
	case !had:
		return c.of.addTheirs(name, scene)
	}
	now, err := c.of.find(id)
	if errors.Is(err, ErrNotFound) {
		return nil // the person has deleted it meanwhile
	}
	if err != nil {
		return err
	}
	mine, err := c.of.drawn(id)
	if err != nil {
		return err
	}
	if sha256.Sum256(mine) != began {
		saved, err := c.of.saveBeside(id, mine)
		if err != nil {
			return err
		}
		taken.Beside = append(taken.Beside, Beside{Name: now.Name, Saved: saved.Name})
	}
	if err := os.MkdirAll(filepath.Dir(c.of.scene(id)), 0o755); err != nil {
		return err
	}
	return wholefile.Write(c.of.scene(id), scene, 0o644)
}

// addTheirs adds a drawing that an agent has made, whatever it has called it.
func (f Folder) addTheirs(name string, scene []byte) error {
	all, err := f.List()
	if err != nil {
		return err
	}
	if name, err = clean(name); err != nil || name == "" {
		name = numbered(all)
	}
	_, err = f.add(all, about{Name: name}, scene)
	return err
}

// drawn returns the scene of a drawing, or nil when there is none yet.
func (f Folder) drawn(id string) ([]byte, error) {
	scene, err := wholefile.Read(f.scene(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return scene, err
}

// isScene reports whether Excalidraw can open it.
func isScene(raw []byte) bool {
	var scene struct {
		Elements []jsontext.Value `json:"elements"`
	}
	return json.Unmarshal(raw, &scene, jsonopt.Read) == nil && scene.Elements != nil
}
