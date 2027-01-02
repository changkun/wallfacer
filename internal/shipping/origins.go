// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/release"
)

// originsKept is how many answers of git are kept. What a commit has never changes, so they
// are only forgotten to use no more memory.
const originsKept = 2000

// Origins finds the commit that wrote a line of code which an error names. It is slow for a
// large repository and always the same, so an answer is kept.
type Origins struct {
	mu    sync.Mutex
	files map[string][]string // of a commit, by folder and commit
	lines map[string]string   // commits, by folder, commit and line
}

// commitOf returns the commit that wrote the line that an error names as "file:line", as of the
// commit at. It returns "" when that is no line of the repository, or a file that could be
// several.
func (o *Origins) commitOf(ctx context.Context, code place.Place, folder, at, named string) string {
	key := folder + "\x00" + at + "\x00" + named
	o.mu.Lock()
	known, ok := o.lines[key]
	o.mu.Unlock()
	if ok {
		return known
	}
	commit := ""
	repo := code.Repository(folder)
	if file, line, ok := o.lineAt(ctx, repo, folder, at, named); ok {
		// Without an answer it is only not said whose work it is.
		if wrote, err := repo.Writers(ctx, file, line, line, at); err == nil && len(wrote) == 1 {
			commit = wrote[0]
		}
	}
	if ctx.Err() != nil {
		return "" // git was stopped, which says nothing
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.lines == nil || len(o.lines) >= originsKept {
		o.lines = map[string]string{}
	}
	o.lines[key] = commit
	return commit
}

func (o *Origins) lineAt(ctx context.Context, repo place.Repository, folder, at, named string) (file string, line int, ok bool) {
	name, number, _ := strings.CutLast(named, ":")
	line, err := strconv.Atoi(number)
	if err != nil || line < 1 {
		return "", 0, false
	}
	file, ok = sameFile(o.filesAt(ctx, repo, folder, at), name)
	return file, line, ok
}

// filesAt returns the paths of the files that a commit has.
func (o *Origins) filesAt(ctx context.Context, repo place.Repository, folder, at string) []string {
	key := folder + "\x00" + at
	o.mu.Lock()
	defer o.mu.Unlock()
	if files, ok := o.files[key]; ok {
		return files
	}
	files, err := repo.FilesAt(ctx, at)
	if err != nil {
		return nil // it is only not said whose work it can be
	}
	// Those of older versions are not asked for again.
	if len(o.files) > 8 || o.files == nil {
		o.files = map[string][]string{}
	}
	o.files[key] = files
	return files
}

// sameFile returns the one of files that name means. A program names its files as they were
// where it was built, such as "/app/web/app.js" or "webpack:///./web/app.js", so the end of
// one path has to be the whole other one.
func sameFile(files []string, name string) (file string, ok bool) {
	if _, after, scheme := strings.Cut(name, "://"); scheme {
		name = after
	}
	name = path.Clean("/" + strings.ReplaceAll(name, `\`, "/"))
	var below []string // files whose path ends like name
	for _, f := range files {
		switch {
		case strings.HasSuffix(name, "/"+f):
			// Of these, the longest one says most.
			if len(f) > len(file) {
				file = f
			}
		case strings.HasSuffix(f, name):
			below = append(below, f)
		}
	}
	if file == "" && len(below) == 1 {
		file = below[0]
	}
	return file, file != ""
}

// WriterOf returns the task that wrote lines of a file, as they are now in its folder. There is
// none when a line is not committed or not the work of a task, and when they are of several.
func WriterOf(ctx context.Context, code place.Place, folder, file string, from, to int, work []Work) (writer TaskName, ok bool) {
	repo := code.Repository(folder)
	commits, err := repo.Writers(ctx, file, from, to, "")
	if err != nil || len(commits) == 0 {
		return TaskName{}, false
	}
	hashes, err := repo.Hashes(ctx)
	if err != nil {
		return TaskName{}, false
	}
	var all []release.Commit
	for _, hash := range hashes {
		all = append(all, release.Commit{Hash: hash})
	}
	here := slices.DeleteFunc(slices.Clone(work), func(w Work) bool { return w.Folder != folder || w.Tip == "" })
	for n, commit := range commits {
		i := slices.IndexFunc(all, func(c release.Commit) bool { return c.Hash == commit })
		if i < 0 {
			return TaskName{}, false
		}
		of := ownerOf(all, i, here)
		if of == nil || n > 0 && of.Task.ID != writer.ID {
			return TaskName{}, false
		}
		writer = of.Task
	}
	return writer, true
}
