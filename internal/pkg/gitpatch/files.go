// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitpatch

import (
	"regexp"
	"strconv"
	"strings"
)

// A File is the change to one file.
type File struct {
	Path string // as the change leaves it
	// Head are the lines before the first hunk, such as "new file mode 100644", without
	// those that only name the file.
	Head  []string
	Hunks []Hunk
}

// A Hunk is a part of a change, with the lines around it.
type Hunk struct {
	Head string // such as "@@ -1,3 +1,4 @@ func Get()"
	// Old and New are the numbers of its first line in the file as it was and as it is.
	Old, New int
	// Lines have the sign of what they are in front: "+", "-", a space, or "\" for a note.
	Lines []string
}

var hunkHead = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// Files takes a patch apart, file by file.
func Files(patch string) []File {
	var files []File
	for line := range strings.Lines(patch) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "diff --git ") {
			files = append(files, File{Path: nameIn(line)})
			continue
		}
		if len(files) == 0 {
			continue // the message of a commit
		}
		f := &files[len(files)-1]
		if head := hunkHead.FindStringSubmatch(line); head != nil {
			from, _ := strconv.Atoi(head[1]) // the pattern has digits only
			to, _ := strconv.Atoi(head[2])
			f.Hunks = append(f.Hunks, Hunk{Head: line, Old: from, New: to})
			continue
		}
		if len(f.Hunks) == 0 {
			f.readHead(line)
			continue
		}
		last := &f.Hunks[len(f.Hunks)-1]
		last.Lines = append(last.Lines, line)
	}
	return files
}

// readHead reads a line before the first hunk.
func (f *File) readHead(line string) {
	if name, ok := strings.CutPrefix(line, "+++ "); ok {
		if name = unquote(name); name != "/dev/null" {
			f.Path = strings.TrimPrefix(name, "b/")
		}
		return
	}
	if name, ok := strings.CutPrefix(line, "rename to "); ok {
		f.Path = unquote(name)
	}
	f.Head = append(f.Head, line)
}

// nameIn returns the name in the first line of the change to a file. It is the same on both
// sides, or later lines have it. A name in quotes has no space outside of them.
func nameIn(line string) string {
	names := strings.TrimPrefix(line, "diff --git ")
	if strings.HasPrefix(names, `"`) {
		_, second, _ := strings.Cut(names, `" `)
		return strings.TrimPrefix(unquote(second), "b/")
	}
	return strings.TrimPrefix(names[(len(names)+1)/2:], "b/")
}

// unquote returns a name that git has put into quotes, because it has a sign that is not
// plain. A tab ends a name with a space in it.
func unquote(name string) string {
	name = strings.TrimSuffix(name, "\t")
	if plain, err := strconv.Unquote(name); err == nil && strings.HasPrefix(name, `"`) {
		return plain
	}
	return name
}

// Side returns the text of the file as it is, or with old as it was, as far as the patch shows
// it. The lines have the numbers that they have in the file, and those that are not in the
// patch are empty.
func (f File) Side(old bool) string {
	var lines []string
	for _, hunk := range f.Hunks {
		first, other := hunk.New, "-"
		if old {
			first, other = hunk.Old, "+"
		}
		for len(lines) < first-1 {
			lines = append(lines, "")
		}
		for _, line := range hunk.Lines {
			if !strings.HasPrefix(line, other) && !strings.HasPrefix(line, `\`) && line != "" {
				lines = append(lines, line[1:])
			}
		}
	}
	return strings.Join(lines, "\n")
}
