// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/folderlist"
)

// firstTrack is the track of the first spec of a workspace. The instructions of the chat
// name the same (spec_system_empty.tmpl).
const firstTrack = "default"

// A Home is where new specs go: a track in a folder of the workspace.
type Home struct {
	Folder string
	Track  string
	open   int // specs that are neither complete nor archived
	all    int
}

// HomeOf returns where a new spec of the workspace goes: to the track with most open specs.
// Without an open one it is the track with most specs, archived ones too, or a directory
// that is there for them. A track that is named is looked for in all folders first. In a
// workspace without specs it is made in the first folder.
func HomeOf(folders []string, track string) Home {
	var homes []Home
	for _, folder := range folders {
		homes = append(homes, homesIn(folder)...)
	}
	named := slices.DeleteFunc(slices.Clone(homes), func(h Home) bool { return h.Track != track })
	if len(named) > 0 {
		homes = named
	}
	home := Home{Track: firstTrack}
	if len(homes) > 0 {
		// Of equals the first is taken: of the first folder, and by name in it.
		slices.SortStableFunc(homes, func(a, b Home) int { return cmp.Or(b.open-a.open, b.all-a.all) })
		home = homes[0]
	} else if len(folders) > 0 {
		home.Folder = folders[0]
	}
	home.Track = cmp.Or(track, home.Track)
	return home
}

// homesIn returns the tracks of a folder by name. One whose specs cannot be read has none.
func homesIn(folder string) []Home {
	dir := filepath.Join(folder, "specs")
	entries, err := folderlist.Read(dir)
	if err != nil {
		return nil
	}
	tree, err := BuildTree(dir)
	if err != nil {
		return nil
	}
	tracks := map[string]*Home{}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && filepath.Ext(e.Name()) != ".md" {
			tracks[e.Name()] = &Home{Folder: folder, Track: e.Name()}
		}
	}
	for path, node := range tree.All {
		track := Track(path)
		if track == "" || node.Value == nil || node.Value.Doc {
			continue
		}
		if tracks[track] == nil { // all of its specs are archived
			tracks[track] = &Home{Folder: folder, Track: track}
		}
		tracks[track].all++
		if !node.Value.Settled() {
			tracks[track].open++
		}
	}
	homes := make([]Home, 0, len(tracks))
	for _, home := range tracks {
		homes = append(homes, *home)
	}
	slices.SortFunc(homes, func(a, b Home) int { return cmp.Compare(a.Track, b.Track) })
	return homes
}
