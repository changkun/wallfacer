// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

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
func Touched(ctx context.Context, folder string, work []Work) ([]TouchedFile, error) {
	commits, err := touching(ctx, folder)
	if err != nil {
		return nil, err
	}
	known, err := uncommitted(ctx, folder)
	if err != nil {
		return nil, err
	}
	mine := inFolder(work, folder)
	line := make([]release.Commit, len(commits))
	for i, c := range commits {
		line[i].Hash = c.hash
	}
	files := []TouchedFile{}
	for i, c := range commits {
		task := taskOf(line, i, c.message, mine)
		for _, path := range c.paths {
			if known[path] {
				continue
			}
			known[path] = true
			if task == nil {
				continue
			}
			if _, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(path))); err != nil {
				continue // the task has deleted it
			}
			files = append(files, TouchedFile{Folder: folder, Path: path, At: c.at, Task: *task})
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

type touchingCommit struct {
	hash    string
	at      time.Time
	message string
	paths   []string
}

// touching returns the newest commits of the folder with the files that each has changed.
func touching(ctx context.Context, folder string) ([]touchingCommit, error) {
	// A control character stands before each commit and one after its message, since -z ends
	// both the parts of a commit and the names of the files with the same sign.
	const begin, end = "\x01", "\x02"
	out, err := cmdexec.Git(folder, "log", "-z", "--relative", "--name-only", "--no-renames",
		"--max-count="+strconv.Itoa(commitsTouched), "--format=%x01%H%x00%ct%x00%B%x02", "HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("read which files the commits of %s changed: %w", folder, err)
	}
	var commits []touchingCommit
	for part := range strings.SplitSeq(out, begin) {
		head, names, _ := strings.Cut(part, end)
		fields := strings.SplitN(head, "\x00", 3)
		if len(fields) < 3 {
			continue // what stands before the first commit
		}
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("read when %s of %s was made: %w", fields[0], folder, err)
		}
		c := touchingCommit{hash: fields[0], at: time.Unix(seconds, 0).UTC(), message: fields[2]}
		for name := range strings.SplitSeq(names, "\x00") {
			if name = strings.TrimPrefix(name, "\n"); name != "" {
				c.paths = append(c.paths, name)
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// uncommitted returns the files in the folder that are not as the last commit has them.
func uncommitted(ctx context.Context, folder string) (map[string]bool, error) {
	out, err := cmdexec.Git(folder, "diff", "-z", "--relative", "--name-only", "--no-renames", "HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("read which files of %s are not committed: %w", folder, err)
	}
	changed := map[string]bool{}
	for name := range strings.SplitSeq(out, "\x00") {
		changed[name] = true
	}
	return changed, nil
}
