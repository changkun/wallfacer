// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"path/filepath"

	"latere.ai/x/wallfacer/internal/pkg/headline"
)

// ideas is a list of what archived specs leave behind. It has no design and stays vague.
const ideas = "specs/ideas.md"

// VagueTexts are the texts of the vague specs of a folder at one moment, by their paths.
type VagueTexts map[string]string

// ReadVague returns the texts of the vague specs of a folder. In one without specs there are none.
func ReadVague(folder string) VagueTexts {
	texts := VagueTexts{}
	tree, err := BuildTree(filepath.Join(folder, "specs"))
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

// DraftWritten makes the vague specs of a folder drafted whose text was written since before,
// and returns that change, which is not committed. The outline of a new spec is no text.
func DraftWritten(folder string, before VagueTexts) Change {
	defer changing.Lock(folder)()
	var turns []turn
	for path, text := range ReadVague(folder) {
		if text == before[path] || headline.Sentence(text) == "" {
			continue
		}
		f := File{Folder: folder, Path: path, Abs: filepath.Join(folder, filepath.FromSlash(path))}
		turns = append(turns, f.with(map[string]any{"status": string(StatusDrafted)}))
	}
	return each(folder, turns)
}
