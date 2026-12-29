// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ErrAlreadyHasFrontmatter is returned for a document that already begins with a
// frontmatter block, so there is nothing to add.
var ErrAlreadyHasFrontmatter = errors.New("file already has frontmatter")

// withHeader returns the text of a plain document at path with the header of a spec before it,
// so that the document gets a status. What the options leave out is filled in: the title from
// the first heading or else the name of the file, the status drafted, the effort medium, the
// author from git and the current time. The error is [ErrAlreadyHasFrontmatter] for a text that
// has a header.
func withHeader(text, path string, opts ScaffoldOptions) (string, error) {
	content := strings.ReplaceAll(text, "\r\n", "\n")
	if strings.HasPrefix(content, "---\n") {
		return "", ErrAlreadyHasFrontmatter
	}
	title := opts.Title
	if title == "" {
		title = firstH1(content, TitleFromFilename(path))
	}
	author := opts.Author
	if author == "" {
		author = authorIn(opts.Place.Folder)
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	status, effort := cmp.Or(opts.Status, StatusDrafted), cmp.Or(opts.Effort, EffortMedium)
	return renderFrontmatter(title, status, effort, author, opts.DependsOn, now) + "\n" + content, nil
}

// withFields returns the text of a spec with other values for fields of its header. The body and
// the order of the fields stay. The keys are the names of the fields in YAML, such as "status".
//
// Supported value types:
//   - nil: serialized as YAML null
//   - string: plain scalar
//   - *string: nil → null, non-nil → plain scalar
//   - time.Time: formatted as YYYY-MM-DD
//   - Date: formatted as YYYY-MM-DD
//   - other: fmt.Sprint fallback
func withFields(text string, updates map[string]any) (string, error) {
	if len(updates) == 0 {
		return text, nil
	}

	// Normalize CRLF to LF so files round-tripped through git on Windows
	// (core.autocrlf=true) parse the same as LF-only files.
	content := strings.ReplaceAll(text, "\r\n", "\n")

	// Split into frontmatter and body using the same logic as parse.go.
	if !strings.HasPrefix(content, "---\n") {
		return "", errors.New("missing frontmatter: file must start with ---")
	}

	rest := content[4:] // skip opening "---\n"
	end := strings.Index(rest, "\n---\n")
	bodyStart := end + 5 // skip the full "\n---\n" delimiter (5 bytes)
	if end < 0 {
		if strings.HasSuffix(rest, "\n---") {
			end = len(rest) - 3
			bodyStart = len(rest) + 1 // past the closing "---", no body
		} else {
			return "", errors.New("missing frontmatter: no closing --- delimiter")
		}
	}

	fmText := rest[:end]
	body := ""
	if bodyStart <= len(rest) {
		body = rest[bodyStart:]
	}

	// Parse frontmatter into yaml.Node to preserve ordering.
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(fmText), &doc); err != nil {
		return "", fmt.Errorf("parse frontmatter: %w", err)
	}

	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return "", errors.New("unexpected YAML structure: expected document node")
	}
	mapping := doc.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return "", errors.New("unexpected YAML structure: expected mapping node")
	}

	// In a fixed order, so that fields that are new have the same one in every text.
	for _, key := range slices.Sorted(maps.Keys(updates)) {
		valNode := toYAMLNode(updates[key])
		if !updateMappingKey(mapping, key, valNode) {
			// Key not found — append.
			mapping.Content = append(mapping.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: key},
				valNode,
			)
		}
	}

	// Re-serialize the frontmatter.
	var buf strings.Builder
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return "", fmt.Errorf("serialize frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("close yaml encoder: %w", err)
	}

	// yaml.Encoder produces a trailing "...\n" document end marker; strip it.
	fmOut := buf.String()
	fmOut = strings.TrimSuffix(fmOut, "...\n")
	fmOut = strings.TrimRight(fmOut, "\n")

	// Reassemble the file.
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString(fmOut)
	out.WriteString("\n---\n")
	out.WriteString(body)

	return out.String(), nil
}

// updateMappingKey finds a key in a YAML mapping node and replaces its value.
// Returns true if the key was found and updated.
func updateMappingKey(mapping *yaml.Node, key string, val *yaml.Node) bool {
	for i := 0; i < len(mapping.Content)-1; i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1] = val
			return true
		}
	}
	return false
}

// toYAMLNode converts a Go value to a yaml.Node scalar suitable for
// frontmatter fields.
func toYAMLNode(v any) *yaml.Node {
	if v == nil {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}

	switch val := v.(type) {
	case string:
		return &yaml.Node{Kind: yaml.ScalarNode, Value: val}
	case *string:
		if val == nil {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Value: *val}
	case time.Time:
		return &yaml.Node{Kind: yaml.ScalarNode, Value: val.Format(time.DateOnly)}
	case Date:
		return &yaml.Node{Kind: yaml.ScalarNode, Value: val.Format(time.DateOnly)}
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Value: fmt.Sprint(val)}
	}
}
