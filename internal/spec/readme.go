// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// roadmap is the address of the document with a row for each spec.
const roadmap = specsPrefix + "README.md"

// Meta is what the row of a new spec says.
type Meta struct {
	// Path is the workspace-relative spec path, e.g.
	// "specs/local/auth-refactor.md". The track segment (first directory
	// after "specs/") drives which section of the README the entry is
	// placed under.
	Path string

	// Title defaults to a title-cased filename via [TitleFromFilename]
	// when empty, mirroring the Scaffold behavior.
	Title string

	// Status is the spec's lifecycle state. Empty values render as
	// "(status unset)" so the table stays lint-clean even if the caller
	// forgets to populate the field.
	Status Status

	// Summary is one sentence on what the spec delivers. Without it, the row has the title.
	Summary string
}

// trackHeading is the heading of a new section for a track: the name of its directory in words.
func trackHeading(track string) string {
	return "## " + titleCase(strings.ReplaceAll(track, "_", "-"))
}

// titleCase splits on hyphens and upper-cases the first letter of each
// word. Avoids pulling in `golang.org/x/text/cases` for a tiny
// presentation concern.
func titleCase(s string) string {
	parts := strings.Split(s, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

// Track returns the track of the spec at a path such as "specs/local/foo.md",
// here "local". A path that is in no track has the empty one.
func Track(specPath string) string {
	clean := filepath.ToSlash(filepath.Clean(specPath))
	parts := strings.Split(clean, "/")
	if len(parts) < 3 || parts[0] != "specs" {
		return ""
	}
	return parts[1]
}

// statusDisplay converts a [Status] into the label used in the README's
// "Status" column. Empty values render as `(status unset)` to keep the
// table visually valid.
func statusDisplay(s Status) string {
	switch s {
	case StatusComplete, StatusArchived:
		return "**" + titleCase(string(s)) + "**"
	case "":
		return "(status unset)"
	default:
		// Title-case the slug: drafted → Drafted, in-progress → In
		// Progress (not a current value but kept forward-compatible).
		return titleCase(string(s))
	}
}

// inCell is a text as one line that does not end the cell of a table.
func inCell(s string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "|", "\\|")
}

// specTrackRelativePath converts a workspace-relative spec path into the
// track-relative link target used in the README, e.g.
// "specs/local/auth.md" → "local/auth.md". Returns the original path
// unchanged when it does not begin with "specs/".
func specTrackRelativePath(specPath string) string {
	clean := filepath.ToSlash(filepath.Clean(specPath))
	return strings.TrimPrefix(clean, "specs/")
}

// renderRow emits a single markdown-table row for a spec entry. The
// link text is the filename (stable across renames of the display
// title) and the target is track-relative so it resolves correctly
// from the README's location.
func renderRow(meta Meta) string {
	linkText := filepath.Base(meta.Path)
	linkTarget := specTrackRelativePath(meta.Path)
	return fmt.Sprintf(
		"| [%s](%s) | %s | %s |",
		linkText, linkTarget, statusDisplay(meta.Status),
		inCell(cmp.Or(meta.Summary, meta.Title, TitleFromFilename(meta.Path))),
	)
}

// AddToRoadmap adds a row for a new spec to specs/README.md, in the table of its track or in a
// new section for the track. All else in the file stays as it is. A place without the file
// gets none: whether the project keeps a roadmap is its own decision.
func AddToRoadmap(place Place, newSpec Meta) error {
	track := Track(newSpec.Path)
	if track == "" {
		return fmt.Errorf("invalid spec path %q (must start with specs/<track>/)", newSpec.Path)
	}
	file := place.File(roadmap)
	text, err := wholefile.Read(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	return wholefile.WriteSync(file, []byte(appendToReadme(string(text), track, renderRow(newSpec))), 0o644)
}

// Listed returns the change that made these new specs a row each in the roadmap, as the rows are
// now. It is made already, and is for the commit with the specs, which is to have none of the rows
// that others have added meanwhile.
func Listed(place Place, specs []string) Change {
	text, err := wholefile.Read(place.File(roadmap))
	if err != nil {
		return Change{place: place} // a project without a roadmap
	}
	c := Change{place: place}
	for _, path := range specs {
		if row := rowOf(string(text), path); row != "" {
			c.rows = append(c.rows, row)
		}
	}
	return c
}

// rowOf returns the row of a spec in the tables of the roadmap, or "" without one.
func rowOf(content, path string) string {
	for line := range strings.Lines(content) {
		if line = strings.TrimRight(line, "\r\n"); strings.HasPrefix(strings.TrimSpace(line), "|") && specOfRow(strings.Split(line, "|")) == path {
			return line
		}
	}
	return ""
}

// withRows adds the rows of specs that have none in the roadmap.
func withRows(content string, rows []string) string {
	for _, row := range rows {
		if path := specOfRow(strings.Split(row, "|")); rowOf(content, path) == "" {
			content = appendToReadme(content, Track(path), row)
		}
	}
	return content
}

// appendToReadme inserts a row into the existing
// README content, returning the new full text. The algorithm operates
// on line ranges so custom prose outside track tables is preserved
// exactly.
//
// Dispatch:
//   - If the file has a section of the track (see [sectionOf]) with a
//     markdown table, append a row to the end of that table.
//   - If the heading exists but the next non-blank block is not a
//     table, insert a fresh table immediately after the heading's
//     description paragraph(s).
//   - If there is no such section, append a new one to the bottom of the
//     file.
func appendToReadme(content, track, row string) string {
	lines := strings.Split(content, "\n")
	headingIdx := sectionOf(lines, track)

	if headingIdx == -1 {
		return ensureTrailingNewline(content) + "\n" +
			renderNewTrackSection(track, row)
	}

	// Find the end of the track's content (next `## ` heading or EOF)
	// and within that range locate the last row of the existing table
	// or the first line that looks like table rule to anchor insertion.
	nextHeadingIdx := len(lines)
	for j := headingIdx + 1; j < len(lines); j++ {
		if strings.HasPrefix(lines[j], "## ") {
			nextHeadingIdx = j
			break
		}
	}

	tableStart := -1
	for j := headingIdx + 1; j < nextHeadingIdx; j++ {
		if strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
			tableStart = j
			break
		}
	}

	if tableStart == -1 {
		// Heading exists, no table in this section. Insert a table at
		// the top of the section body (right after any description
		// paragraphs — we place it immediately after the first blank
		// line that follows the heading, falling back to directly
		// after the heading when there is no body yet).
		insertAt := headingIdx + 1
		for j := headingIdx + 1; j < nextHeadingIdx; j++ {
			if strings.TrimSpace(lines[j]) == "" {
				insertAt = j
				break
			}
			insertAt = j + 1
		}
		table := []string{
			"",
			"| Spec | Status | Delivers |",
			"|------|--------|----------|",
			row,
			"",
		}
		merged := append([]string{}, lines[:insertAt]...)
		merged = append(merged, table...)
		merged = append(merged, lines[insertAt:]...)
		return strings.Join(merged, "\n")
	}

	// Walk forward from tableStart to the last contiguous row (line
	// that starts with "|" after trimming). Rows end at the first
	// non-row line (blank, prose, EOF, next heading).
	lastRow := tableStart
	for j := tableStart; j < nextHeadingIdx; j++ {
		if strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
			lastRow = j
			continue
		}
		break
	}
	merged := append([]string{}, lines[:lastRow+1]...)
	merged = append(merged, row)
	merged = append(merged, lines[lastRow+1:]...)
	return strings.Join(merged, "\n")
}

// sectionOf returns the line of the heading of a track's section, or -1 without one. That is the
// section whose table has specs of the track, because a project calls its sections what it
// likes, and before the first spec the one with the heading that a new section would have.
func sectionOf(lines []string, track string) int {
	row := regexp.MustCompile(`^\s*\|[^|]*\]\((?:\./)?` + regexp.QuoteMeta(track) + `/`)
	heading, named := -1, -1
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "## "):
			heading = i
			if named < 0 && strings.TrimRight(line, " \t\r") == trackHeading(track) {
				named = i
			}
		case heading >= 0 && row.MatchString(line):
			return heading
		}
	}
	return named
}

// renderNewTrackSection emits a full `## <Track>` heading + table
// block with a single row. Used when the README lacks a
// heading for the spec's track.
func renderNewTrackSection(track, row string) string {
	var b strings.Builder
	b.WriteString(trackHeading(track) + "\n\n")
	b.WriteString("| Spec | Status | Delivers |\n")
	b.WriteString("|------|--------|----------|\n")
	b.WriteString(row)
	b.WriteString("\n")
	return b.String()
}

func ensureTrailingNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// restateRows gives specs, which are named by their path, their status in the tables of the
// roadmap that have a column Status. As for the check of the specs, a row is about the first spec
// that it links to, and that link is before the status. A cell with more than the name of a status
// was written by somebody who meant it, and stays.
func restateRows(content string, statuses map[string]Status) string {
	lines := strings.Split(content, "\n")
	inTable, column := false, -1
	for i, line := range lines {
		cells := strings.Split(line, "|")
		switch isRow := strings.HasPrefix(strings.TrimSpace(line), "|"); {
		case !isRow:
			inTable = false
		case !inTable:
			inTable = true
			column = slices.IndexFunc(cells, func(cell string) bool { return strings.EqualFold(strings.TrimSpace(cell), "status") })
		case column >= 0 && column < len(cells):
			if status, ok := statuses[specOfRow(cells[:column])]; ok && isStatusCell(cells[column]) {
				cells[column] = strings.Replace(cells[column], strings.TrimSpace(cells[column]), statusDisplay(status), 1)
				lines[i] = strings.Join(cells, "|")
			}
		}
	}
	return strings.Join(lines, "\n")
}

// specOfRow returns the path of the spec that the first link in the cells leads to, or "".
func specOfRow(cells []string) string {
	for _, cell := range cells {
		if link := mdLinkRe.FindStringSubmatch(cell); link != nil {
			return LogicalPath(path.Join(path.Dir(roadmap), link[1]))
		}
	}
	return ""
}

// isStatusCell reports whether a cell says the name of a status, or that there is none, and
// nothing more.
func isStatusCell(cell string) bool {
	plain := func(s string) string { return strings.Trim(strings.TrimSpace(s), "*_`") }
	return slices.ContainsFunc(append(ValidStatuses(), ""), func(s Status) bool {
		return strings.EqualFold(plain(cell), plain(statusDisplay(s)))
	})
}
