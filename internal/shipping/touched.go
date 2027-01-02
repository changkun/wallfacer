// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
)

// A TouchedFile is a file as a task left it: nobody has changed it since.
//
//ts:export TouchedFile
type TouchedFile struct {
	Folder string    `json:"folder"` // as the workspace has it
	Path   string    `json:"path"`   // from the folder, with "/"
	At     time.Time `json:"at"`
	Task   TaskName  `json:"task"`
}

// commitsTouched is how many commits are looked at for the files that tasks changed last.
const commitsTouched = 300

// Touched returns the files in the folder of a repository whose newest change is the work of
// a task, the newest first. A file that somebody changed after the task, or that is not
// committed as it is now, is not among them, so that no task answers for the work of another.
func Touched(ctx context.Context, code place.Place, folder string, work []Work) ([]TouchedFile, error) {
	commits, err := code.Repository(folder).Touched(ctx, commitsTouched)
	if err != nil {
		return nil, err
	}
	mine := inFolder(work, folder)
	line := make([]release.Commit, len(commits))
	for i, c := range commits {
		line[i].Hash = c.Hash
	}
	files, known := []TouchedFile{}, map[string]bool{}
	for i, c := range commits {
		task := taskOf(line, i, c.Message, mine)
		for _, path := range c.Files {
			if known[path] {
				continue
			}
			known[path] = true
			if task != nil {
				files = append(files, TouchedFile{Folder: folder, Path: path, At: c.At, Task: *task})
			}
		}
	}
	return files, nil
}

// taskOf returns the task that made the commit at i, of all with the newest first: the one
// whose work it is part of, or the one that its message names.
func taskOf(all []release.Commit, i int, message string, work []Work) *TaskName {
	if w := ownerOf(all, i, work); w != nil {
		return &w.Task
	}
	for _, entry := range record.In(message) {
		for w := range work {
			if strings.HasPrefix(work[w].Task.ID.String(), entry.Task) {
				return &work[w].Task
			}
		}
	}
	return nil
}
