// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"path"
	"strconv"
	"strings"
	"sync"

	"latere.ai/x/pkg/cmdexec"
)

// originsKept is how many answers of git are kept. What a commit has never changes, so they
// are only forgotten to use no more memory.
const originsKept = 2000

// Origins finds the commit that wrote a line of code which an error names. It is slow for a
// large repository and always the same, so an answer is kept.
type Origins struct {
	mu    sync.Mutex
	files map[string][]string // of a commit, by folder and commit
	lines map[string]string   // commits, by folder, commit and place
}

// commitOf returns the commit that wrote the line at place, which is "file:line" as an
// error names it, as of the commit at. It returns "" when the place names no line of the
// repository, or a file that could be several.
func (o *Origins) commitOf(ctx context.Context, folder, at, place string) string {
	key := folder + "\x00" + at + "\x00" + place
	o.mu.Lock()
	known, ok := o.lines[key]
	o.mu.Unlock()
	if ok {
		return known
	}
	commit := ""
	if file, line, ok := o.lineAt(ctx, folder, at, place); ok {
		commit = blame(ctx, folder, at, file, line)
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

func (o *Origins) lineAt(ctx context.Context, folder, at, place string) (file string, line int, ok bool) {
	cut := strings.LastIndexByte(place, ':')
	if cut < 0 {
		return "", 0, false
	}
	line, err := strconv.Atoi(place[cut+1:])
	if err != nil || line < 1 {
		return "", 0, false
	}
	file, ok = sameFile(o.filesAt(ctx, folder, at), place[:cut])
	return file, line, ok
}

// filesAt returns the paths of the files that a commit has.
func (o *Origins) filesAt(ctx context.Context, folder, at string) []string {
	key := folder + "\x00" + at
	o.mu.Lock()
	defer o.mu.Unlock()
	if files, ok := o.files[key]; ok {
		return files
	}
	out, err := cmdexec.Git(folder, "ls-tree", "-r", "-z", "--name-only", at).WithContext(ctx).Output()
	if err != nil {
		return nil // it is only not said whose work it can be
	}
	// Those of older versions are not asked for again.
	if len(o.files) > 8 || o.files == nil {
		o.files = map[string][]string{}
	}
	o.files[key] = strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	return o.files[key]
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

// blame returns the commit that wrote a line of a file, as of the commit at, or "".
func blame(ctx context.Context, folder, at, file string, line int) string {
	n := strconv.Itoa(line)
	out, err := cmdexec.Git(folder, "blame", "--porcelain", "-L", n+","+n, at, "--", file).WithContext(ctx).Output()
	if err != nil {
		return "" // the file has no such line
	}
	commit, _, _ := strings.Cut(out, " ")
	return strings.TrimPrefix(commit, "^")
}
