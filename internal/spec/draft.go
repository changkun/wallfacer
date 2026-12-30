// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"

	"latere.ai/x/wallfacer/internal/pkg/headline"
)

// ideas is a list of what archived specs leave behind. It has no design and stays vague.
const ideas = specsPrefix + "ideas.md"

// Ideas returns where the ideas are that condensed specs left behind, and false when nothing was
// condensed so far.
func (p Place) Ideas() (file string, found bool) {
	file = p.File(ideas)
	info, err := os.Stat(file)
	return file, err == nil && info.Mode().IsRegular()
}

// VagueTexts are the texts of the vague specs of a place at one moment, by their paths.
type VagueTexts map[string]string

// ReadVague returns the texts of the vague specs of a place. In one without specs there are none.
func ReadVague(place Place) VagueTexts {
	texts := VagueTexts{}
	tree, err := place.Tree()
	if err != nil {
		return texts
	}
	for path, node := range tree.All {
		if s := node.Value; s != nil && !s.Doc && s.Status == StatusVague && path != ideas {
			texts[path] = s.Body
		}
	}
	return texts
}

// DraftWritten makes the vague specs of a place drafted whose text was written since before by
// the one who asks, which wrote tells of a spec, and returns that change, which is not
// committed. The outline of a new spec is no text.
func DraftWritten(place Place, before VagueTexts, wrote func(path string) bool) Change {
	defer changing.Lock(place.Folder)()
	var turns []turn
	for path, text := range ReadVague(place) {
		if text == before[path] || headline.Sentence(text) == "" || !wrote(path) {
			continue
		}
		f := File{Place: place, Path: path, Abs: place.File(path)}
		turns = append(turns, f.with(map[string]any{"status": string(StatusDrafted)}))
	}
	return each(place, turns)
}
