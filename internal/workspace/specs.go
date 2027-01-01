// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/specplace"
)

// SpecsChoices returns what is chosen for the specs of a folder. [specplace.Keeper] says from
// that where they are.
func (w Workspace) SpecsChoices(folder string) specplace.Choices {
	c := specplace.Choices{Workspace: w.Specs}
	if own, chosen := w.SpecsOf[folder]; chosen {
		c.Own = &own
	}
	return c
}

// Specs returns the keeper of the specs that are in the app. [Manager.SpecPlaces] has the places
// of a workspace, wherever they are.
func (m *Manager) Specs() *specplace.Keeper { return m.specs }

// SpecPlaces returns where the specs of the workspace with this data key are, one place for each
// of its folders.
func (m *Manager) SpecPlaces(key string) []spec.Place {
	var ws Workspace
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		logger.Main.Warn("the specs are looked for as if nothing was chosen", "error", err)
	}
	if i := slices.IndexFunc(groups, func(g Workspace) bool { return g.DataKey == key }); i >= 0 {
		ws = groups[i]
	}
	folders := m.FoldersForKey(key)
	places := make([]spec.Place, len(folders))
	for i, folder := range folders {
		places[i] = m.specs.Of(folder, ws.SpecsChoices(folder))
	}
	return places
}

// SpecsSeenFrom returns where the specs are that somebody means who works in a directory: "specs"
// in it, and otherwise those of the folder of a workspace in which it is. One that is in none has
// its specs in "specs".
func (m *Manager) SpecsSeenFrom(dir string) (spec.Place, error) {
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		return spec.Place{}, fmt.Errorf("read the workspaces: %w", err)
	}
	here := spec.In(m.Code, dir, spec.Usual)
	for at := dir; ; at = filepath.Dir(at) {
		for _, ws := range groups { // the one opened last is the first
			if i := slices.IndexFunc(ws.Folders, func(folder string) bool { return sameFolder(folder, at) }); i >= 0 {
				return m.specs.Of(ws.Folders[i], ws.SpecsChoices(ws.Folders[i])), nil
			}
		}
		if _, err := os.Stat(here.Dir); err == nil || filepath.Dir(at) == at {
			return here, nil
		}
	}
}

// checkSpecs makes the choices ready to be stored. had are the folders of the workspace before.
func (w *Workspace) checkSpecs(had []string) (err error) {
	if w.Specs, err = w.Specs.Tidy(); err != nil {
		return err
	}
	w.SpecsOf, err = ofFolders(w, had, w.SpecsOf, specplace.Choice.Tidy)
	return err
}

// takeSpecsChoices gives the workspace the choices that others have made for folders that are
// new in it: their specs are there, whoever looks.
func (w *Workspace) takeSpecsChoices(added []string, others []Workspace) {
	for _, folder := range added {
		if _, chosen := w.SpecsOf[folder]; chosen {
			continue
		}
		if i := slices.IndexFunc(others, func(o Workspace) bool { return o.SpecsOf[folder].Folder != "" }); i >= 0 {
			w.setSpecsOf(folder, others[i].SpecsOf[folder])
		}
	}
}

func (w *Workspace) setSpecsOf(folder string, c specplace.Choice) {
	of := maps.Clone(w.SpecsOf)
	if of == nil {
		of = map[string]specplace.Choice{}
	}
	of[folder] = c
	w.SpecsOf = of
}

// forgetSpecs deletes what the app has of folders that no workspace has any more.
func (m *Manager) forgetSpecs(folders []string, left []Workspace) {
	for _, folder := range folders {
		if slices.ContainsFunc(left, func(w Workspace) bool { return slices.Contains(w.Folders, folder) }) {
			continue
		}
		if err := m.specs.Forget(folder); err != nil {
			logger.Main.Warn("delete workspace: the specs of a repository stay in the app", "folder", folder, "error", err)
		}
	}
}

// KeepSpecsIn chooses a folder for the specs of a repository, in every workspace that has the
// repository and has not chosen another folder of it.
func (m *Manager) KeepSpecsIn(folder string, c specplace.Choice) error {
	return m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		for i, ws := range groups {
			if !slices.Contains(ws.Folders, folder) || ws.SpecsOf[folder].Folder != "" {
				continue
			}
			groups[i].setSpecsOf(folder, c)
		}
		return groups, nil
	})
}
