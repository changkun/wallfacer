// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrMissingFrontmatter is returned by [ParseBytes]/[ParseFile] when a file
// does not begin with a `---` frontmatter block. It is a sentinel so callers
// can distinguish a frontmatter-less file (tolerable: render as a free-form
// doc node) from a malformed-YAML parse failure (a genuine error).
var ErrMissingFrontmatter = errors.New("missing frontmatter: file must start with ---")

// ParseFile reads a spec file from disk and parses its YAML frontmatter
// and markdown body. The path is stored on the returned Spec as-is.
func ParseFile(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read spec %s: %w", path, err)
	}
	return ParseBytes(data, path)
}

// ParseBytes parses a spec document from raw bytes. The path argument is
// stored on the returned Spec for identification (it is not accessed on disk).
func ParseBytes(data []byte, path string) (*Spec, error) {
	if len(data) == 0 {
		return nil, errors.New("empty spec file")
	}

	// Normalize CRLF to LF so files written on Windows (or round-tripped
	// through git with core.autocrlf=true) parse the same as LF-only files.
	content := strings.ReplaceAll(string(data), "\r\n", "\n")

	// Frontmatter must start with "---\n".
	if !strings.HasPrefix(content, "---\n") {
		return nil, ErrMissingFrontmatter
	}

	// Find the closing "---\n" delimiter after the opening one.
	rest := content[4:] // skip opening "---\n"
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		// Also accept "---\n" at the very end (no trailing newline after closing delimiter).
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - 3
		} else {
			return nil, errors.New("missing frontmatter: no closing --- delimiter")
		}
	}

	frontmatter := rest[:end]
	body := ""
	if end+4 < len(rest) {
		body = strings.TrimLeft(rest[end+4:], "\n")
	}

	var s Spec
	if err := yaml.Unmarshal([]byte(frontmatter), &s); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}

	s.Path = path
	s.Body = body

	// Ensure slices are non-nil for consistent downstream handling.
	if s.DependsOn == nil {
		s.DependsOn = []string{}
	}
	if s.Affects == nil {
		s.Affects = []string{}
	}

	return &s, nil
}

// BodyForAnchoring returns the markdown body that comment anchoring operates on.
// For a spec with YAML frontmatter it is the post-frontmatter body; for a
// free-form (frontmatter-less) document the whole file is the body, because such
// files render as read-only doc nodes (see [ErrMissingFrontmatter]) yet still
// accept comments. Only a genuine parse failure (malformed YAML, unterminated
// frontmatter) returns an error, so callers keep rejecting those while
// tolerating free-form specs. The create and reposition paths MUST share this:
// an anchor computed on one body must resolve against the same body on the next
// load, or every free-form comment orphans the moment it is reloaded.
func BodyForAnchoring(data []byte, path string) (string, error) {
	parsed, err := ParseBytes(data, path)
	switch {
	case err == nil:
		return parsed.Body, nil
	case errors.Is(err, ErrMissingFrontmatter):
		// The whole file is the body. Normalize CRLF so it (and every hash
		// derived from it) matches the frontmatter path, which ParseBytes
		// already normalizes before extracting the body.
		return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
	default:
		return "", err
	}
}

// trackFromPath extracts the track (second directory component) from a
// spec's relative path. E.g., "specs/local/foo/bar.md" → "local".
// The leading "specs/" prefix is stripped before extracting the track.
func trackFromPath(path string) string {
	p := strings.TrimPrefix(path, "specs/")
	track, _, ok := strings.Cut(p, "/")
	if !ok {
		return ""
	}
	return track
}
