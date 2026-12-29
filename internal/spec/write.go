// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// ErrAlreadyHasFrontmatter is returned by [InjectFrontmatter] when the target
// file already begins with a frontmatter block, so there is nothing to inject.
var ErrAlreadyHasFrontmatter = errors.New("file already has frontmatter")

// InjectFrontmatter gives a plain document the header of a spec, as [withHeader] does.
func InjectFrontmatter(path string, opts ScaffoldOptions) error {
	return rewrite(path, func(text string) (string, error) { return withHeader(text, path, opts) })
}

// UpdateFrontmatter sets fields in the header of a spec, as [withFields] does.
func UpdateFrontmatter(path string, updates map[string]any) error {
	return rewrite(path, func(text string) (string, error) { return withFields(text, updates) })
}

// rewrite replaces a file as a whole with the text that change answers with.
func rewrite(path string, change func(text string) (string, error)) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	data, err := wholefile.Read(path)
	if err != nil {
		return fmt.Errorf("read spec: %w", err)
	}
	text, err := change(string(data))
	if err != nil || text == string(data) {
		return err
	}
	if err := wholefile.Write(path, []byte(text), info.Mode()); err != nil {
		return fmt.Errorf("write spec: %w", err)
	}
	return nil
}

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
		author = ResolveAuthor()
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

// Edit is a change to the frontmatter of one file, as [UpdateFrontmatter] takes it.
type Edit struct {
	Path    string
	Updates map[string]any
}

// UpdateAll applies every edit or none, as [changeAll] does.
func UpdateAll(edits []Edit) (undo func() error, err error) {
	paths := make([]string, len(edits))
	for i, e := range edits {
		paths[i] = e.Path
	}
	return changeAll(paths, func(i int, _ os.FileMode) error {
		return UpdateFrontmatter(paths[i], edits[i].Updates)
	})
}

// changeAll changes every file or none: when one fails, the files changed before it get their
// old content back. change gets the number of the path and the mode of the file. On success
// changeAll returns undo, which gives every file its old content back.
func changeAll(paths []string, change func(i int, perm os.FileMode) error) (undo func() error, err error) {
	type original struct {
		path string
		data []byte
		perm os.FileMode
	}
	var originals []original
	undo = func() error {
		var errs []error
		for _, o := range originals {
			if err := wholefile.Write(o.path, o.data, o.perm); err != nil {
				errs = append(errs, fmt.Errorf("restore %s: %w", o.path, err))
			}
		}
		return errors.Join(errs...)
	}
	for i, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, errors.Join(err, undo())
		}
		data, err := wholefile.Read(path)
		if err != nil {
			return nil, errors.Join(err, undo())
		}
		if err := change(i, info.Mode()); err != nil {
			return nil, errors.Join(fmt.Errorf("%s: %w", path, err), undo())
		}
		originals = append(originals, original{path, data, info.Mode()})
	}
	return undo, nil
}
