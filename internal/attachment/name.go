// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package attachment

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"latere.ai/x/pkg/sanitize"
)

// mostNameBytes leaves room for a number behind the name; file systems end at 255.
const mostNameBytes = 120

// onlyOnWindows matches what Windows takes for a device, whatever its ending.
var onlyOnWindows = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

// Cleaned returns what somebody else says about a file, with a name that it can have here.
func (f File) Cleaned() File {
	f.Name, f.Size = cleanName(f.Name), max(0, f.Size)
	return f
}

// cleanName returns the name of a file as every system can store it and an agent
// can name it: without folders, and never empty.
func cleanName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		switch {
		case !unicode.IsGraphic(r) || r == unicode.ReplacementChar:
			return -1
		case strings.ContainsRune(`<>:"|?*`, r):
			return '_'
		case unicode.IsSpace(r): // of many widths, which nobody can type again
			return ' '
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if onlyOnWindows.MatchString(name) {
		name = "_" + name
	}
	ending := filepath.Ext(name)
	if len(ending) > 20 || ending == name { // a sentence with a dot in it, or .gitignore
		ending = ""
	}
	name = sanitize.TruncateBytes(strings.TrimSuffix(name, ending), mostNameBytes) + ending
	if name == "" {
		return "file"
	}
	return name
}
