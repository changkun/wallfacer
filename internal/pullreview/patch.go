// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// fileChange is the change to one file.
type fileChange struct {
	path string // as the change leaves it
	// numbered is the change with the number that each line has in the new file, so that an
	// agent need not count.
	numbered string
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

// split returns the changes in a patch of git, file by file.
func split(patch string) []fileChange {
	var files []fileChange
	var out strings.Builder
	next, inHunk := 0, false // the number of the next line of the new file
	end := func() {
		if len(files) > 0 {
			files[len(files)-1].numbered = strings.TrimSuffix(out.String(), "\n")
		}
		out.Reset()
	}
	for line := range strings.Lines(patch) {
		line = strings.TrimSuffix(line, "\n")
		begin := hunk.FindStringSubmatch(line)
		switch {
		case strings.HasPrefix(line, "diff --git "):
			end()
			files, inHunk = append(files, fileChange{path: nameIn(line)}), false
			continue
		case begin != nil:
			inHunk = true
			next, _ = strconv.Atoi(begin[1]) // the pattern has digits only
			fmt.Fprintf(&out, "%s\n", line)
			continue
		case !inHunk:
			if keep := headOf(&files[len(files)-1], line); keep != "" {
				fmt.Fprintf(&out, "%s\n", keep)
			}
			continue
		}
		number := ""
		if !strings.HasPrefix(line, "-") && !strings.HasPrefix(line, `\`) {
			number = strconv.Itoa(next)
			next++
		}
		fmt.Fprintf(&out, "%6s %s\n", number, line)
	}
	end()
	return files
}

// headOf reads a line before the first hunk of a file. It returns what an agent has to know
// of it.
func headOf(f *fileChange, line string) string {
	if name, ok := strings.CutPrefix(line, "+++ "); ok {
		if name = unquote(name); name != "/dev/null" {
			f.path = strings.TrimPrefix(name, "b/")
		}
		return ""
	}
	if name, ok := strings.CutPrefix(line, "rename to "); ok {
		f.path = unquote(name)
	}
	for _, said := range []string{"new file", "deleted file", "old mode", "new mode", "rename from ", "Binary files "} {
		if strings.HasPrefix(line, said) {
			return line
		}
	}
	return ""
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
