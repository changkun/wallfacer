// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/spec"
)

// specPlaces returns where the specs of the workspace are now, one place for each of its folders.
func (b *Board) specPlaces() []spec.Place { return b.workspace.SpecPlaces(b.key) }

// readySpecPlaces returns the places after they were made ready for somebody to write there.
func (b *Board) readySpecPlaces(ctx context.Context) []spec.Place {
	places := b.specPlaces()
	for _, p := range places {
		if err := b.workspace.Specs().Ready(ctx, p); err != nil {
			logger.Handler.Error("specs cannot be written in the app", "folder", p.Folder, "error", err)
		}
	}
	return places
}

// keepsSpecs reports whether the specs of a folder are in the app, where nobody else has them.
func (b *Board) keepsSpecs(folder string) bool {
	return slices.ContainsFunc(b.specPlaces(), func(p spec.Place) bool { return p.Folder == folder && p.Outside() })
}

// findSpec returns the spec of a folder with this path.
func (b *Board) findSpec(folder, path string) (spec.File, bool) {
	places := b.specPlaces()
	i := slices.IndexFunc(places, func(p spec.Place) bool { return p.Folder == folder })
	if i < 0 {
		return spec.File{}, false
	}
	return spec.Find(places[i:i+1], path)
}

// specInsteadOf returns the spec that a path in a folder means although no file is there: one in
// the archive, or one whose specs are not in "specs".
func (b *Board) specInsteadOf(path, folder string) (spec.File, bool) {
	if _, err := os.Stat(path); err == nil {
		return spec.File{}, false
	}
	address, err := filepath.Rel(folder, path)
	if err != nil {
		return spec.File{}, false
	}
	return b.findSpec(folder, filepath.ToSlash(address))
}

// repositoryOf returns the repository that takes the changes to files that are opened in a
// folder, or "" for one without versions, such as that of the pages.
func (b *Board) repositoryOf(folder string) string {
	if b.hasFolder(folder) {
		return folder
	}
	for _, p := range b.specPlaces() {
		if p.Outside() && p.Dir == folder {
			return p.Versioned()
		}
	}
	return ""
}
