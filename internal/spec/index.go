// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"bufio"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"time"
)

// Index describes a workspace's top-level spec roadmap file
// (`specs/README.md`). Distinct from [Spec] because the roadmap has no
// frontmatter, no lifecycle, and no dependency edges — it's a plain
// markdown document pinned as a first-class entry in the spec explorer.
//
//ts:export SpecIndex
type Index struct {
	// Path is the roadmap file's location relative to the repo root,
	// e.g. "specs/README.md". Always ends in "README.md".
	Path string `json:"path"`

	// Workspace is the absolute workspace root that owns this index.
	// Exposed so the frontend can route …/explorer/file reads to the
	// right mount when multiple workspaces are active.
	Workspace string `json:"workspace"`

	// Title is the text of the first-level Markdown heading in the
	// file ("# <Title>") with leading/trailing whitespace trimmed.
	// Falls back to "Roadmap" when the file has no H1 or is empty.
	Title string `json:"title"`

	// Modified is the file's filesystem mtime. Used by the SSE stream
	// to detect roadmap changes without re-reading the whole file.
	Modified time.Time `json:"modified"`
}

// indexFallbackTitle is the display title used when the README has no
// top-level heading — keeps the pinned explorer entry labeled even for
// stub files.
const indexFallbackTitle = "Roadmap"

// indexTitleScanMax caps how far ResolveIndex will read into a README
// while hunting for the first H1. Large READMEs with very late headings
// are pathological; prefer the fallback over an unbounded read.
const indexTitleScanMax = 200

// ResolveIndex returns the roadmap of a place, `specs/README.md`, with its title and when it was
// changed. It is nil when there is none or when it cannot be read.
func ResolveIndex(place Place) *Index {
	folder, path := place.Folder, place.File(roadmap)
	info, err := place.held().Stat(place.InGit(roadmap))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("spec: skipping unreadable roadmap", "workspace", folder, "path", path, "err", err)
		}
		return nil
	}
	if info.IsDir() {
		return nil
	}
	title, err := place.firstH1At(roadmap, indexFallbackTitle)
	if err != nil {
		// The list still has the roadmap, with the usual title.
		slog.Warn("spec: roadmap title scan failed; using fallback", "workspace", folder, "path", path, "err", err)
		title = indexFallbackTitle
	}
	return &Index{Path: roadmap, Workspace: folder, Title: title, Modified: info.ModTime()}
}

// firstH1At returns the first heading of the file at an address, as [firstH1] does.
func (p Place) firstH1At(address, fallback string) (string, error) {
	data, err := p.held().ReadFile(p.InGit(address))
	if err != nil {
		return "", err
	}
	return firstH1(string(data), fallback), nil
}

// firstH1 scans up to indexTitleScanMax lines of a text and returns the first
// "# heading" (trimmed). Returns fallback when there is none in the scan window.
func firstH1(text, fallback string) string {
	sc := bufio.NewScanner(strings.NewReader(text))
	for i := 0; sc.Scan() && i < indexTitleScanMax; i++ {
		line := strings.TrimRight(sc.Text(), "\r\n")
		if title, ok := strings.CutPrefix(line, "# "); ok {
			if trimmed := strings.TrimSpace(title); trimmed != "" {
				return trimmed
			}
		}
	}
	// Scanner errors on oversized lines etc. — not fatal for title
	// extraction; fall back so the explorer still pins the entry.
	return fallback
}
