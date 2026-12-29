// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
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

// roadmap is the document with a row for each spec, relative to the folder.
const roadmap = "specs/README.md"

// Meta is the minimum information [EnsureReadme] needs to reference a
// freshly scaffolded spec in `specs/README.md`. Summary is an optional
// one-line "delivers…" description; when empty the rendered row uses a
// placeholder so the table remains valid markdown.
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

	// Summary is a one-line "delivers…" sentence. When empty, the row
	// uses a placeholder that invites the agent to back-fill later.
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

// summaryOrPlaceholder returns a safe, single-line summary suitable for
// the table. Newlines and pipe characters are converted to spaces so
// the caller never produces malformed markdown.
func summaryOrPlaceholder(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return "(agent will fill this in)"
	}
	return s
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
		summaryOrPlaceholder(meta.Summary),
	)
}

// EnsureReadme guarantees specs/README.md exists in `workspace` and
// references `newSpec` under the right track table. Creates the file
// with a minimal template when missing; otherwise appends a row to the
// matching track's table (or a new section when the track is absent).
// User-authored prose outside the track tables is preserved
// byte-for-byte.
//
// Writes are atomic — the updated content is rendered to a sibling
// tempfile, fsynced, and renamed into place. A failure mid-rename
// leaves the existing README untouched.
func EnsureReadme(workspace string, newSpec Meta) error {
	if workspace == "" {
		return fmt.Errorf("workspace is required")
	}
	track := Track(newSpec.Path)
	if track == "" {
		return fmt.Errorf("invalid spec path %q (must start with specs/<track>/)", newSpec.Path)
	}
	readmePath := filepath.Join(workspace, filepath.FromSlash(roadmap))

	existing, err := wholefile.Read(readmePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", readmePath, err)
	}
	var next []byte
	if os.IsNotExist(err) || len(existing) == 0 {
		next = []byte(renderInitialReadme(track, newSpec))
	} else {
		next = []byte(appendToReadme(string(existing), track, newSpec))
	}

	if err := os.MkdirAll(filepath.Dir(readmePath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(readmePath), err)
	}
	return wholefile.WriteSync(readmePath, next, 0o644)
}

// renderInitialReadme produces the minimal template used when the
// workspace has no README yet. Includes a short banner noting the
// auto-generated provenance so future manual edits can replace it
// wholesale without fighting the append logic.
func renderInitialReadme(track string, meta Meta) string {
	var b strings.Builder
	b.WriteString("# Specs\n\n")
	b.WriteString("<!-- Auto-generated on first scaffold. Customize the prose freely — future appends only modify the track tables below. -->\n\n")
	b.WriteString(trackHeading(track) + "\n\n")
	b.WriteString("| Spec | Status | Delivers |\n")
	b.WriteString("|------|--------|----------|\n")
	b.WriteString(renderRow(meta))
	b.WriteString("\n")
	return b.String()
}

// appendToReadme inserts a row referencing `meta` into the existing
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
func appendToReadme(content, track string, meta Meta) string {
	lines := strings.Split(content, "\n")
	headingIdx := sectionOf(lines, track)

	if headingIdx == -1 {
		return ensureTrailingNewline(content) + "\n" +
			renderNewTrackSection(track, meta)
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
			renderRow(meta),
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
	newRow := renderRow(meta)
	merged := append([]string{}, lines[:lastRow+1]...)
	merged = append(merged, newRow)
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
// block with a single row for `meta`. Used when the README lacks a
// heading for the spec's track.
func renderNewTrackSection(track string, meta Meta) string {
	var b strings.Builder
	b.WriteString(trackHeading(track) + "\n\n")
	b.WriteString("| Spec | Status | Delivers |\n")
	b.WriteString("|------|--------|----------|\n")
	b.WriteString(renderRow(meta))
	b.WriteString("\n")
	return b.String()
}

func ensureTrailingNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// A restatement is the status that a spec had and the one that it has now.
type restatement struct{ from, to Status }

// restateRows gives the specs their new status in the tables of the roadmap that have a column
// Status. As for the check of the specs, a row is about the first spec that it links to, and that
// link is before the status. A cell that says something else than the old status was written by
// somebody who meant it, and stays. The statuses are by the path of the spec.
func restateRows(content string, statuses map[string]restatement) string {
	lines := strings.Split(content, "\n")
	inTable, status := false, -1
	for i, line := range lines {
		cells := strings.Split(line, "|")
		switch isRow := strings.HasPrefix(strings.TrimSpace(line), "|"); {
		case !isRow:
			inTable = false
		case !inTable:
			inTable = true
			status = slices.IndexFunc(cells, func(cell string) bool { return strings.EqualFold(strings.TrimSpace(cell), "status") })
		case status >= 0 && status < len(cells):
			if r, ok := statuses[specOfRow(cells[:status])]; ok {
				cells[status] = r.in(cells[status])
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

// in returns the cell with the new status of the spec, if it has the old one.
func (r restatement) in(cell string) string {
	plain := func(s string) string { return strings.Trim(s, "*_`") }
	said := strings.TrimSpace(cell)
	if !strings.EqualFold(plain(said), plain(statusDisplay(r.from))) {
		return cell
	}
	return strings.Replace(cell, said, statusDisplay(r.to), 1)
}
