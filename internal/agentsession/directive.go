// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// A directive is a single /spec-new request extracted from the planning
// agent's output stream. Path is required; Title/Status/Effort default
// in [spec.Scaffold]. Body holds every non-directive line the agent
// emitted after the directive line, up to the next directive or the
// end of the turn — appended to the scaffolded file as its content.
type directive struct {
	Path   string
	Title  string
	Status spec.Status
	Effort spec.Effort
	Body   string
}

// directiveScanner turns an assistant-text stream (already split into
// lines) into a slice of [directive] values. It tracks fenced-block
// state so code samples that quote the grammar do not trigger spurious
// scaffolds. Call [directiveScanner.scanLine] for every line in the
// order the agent emitted them, then [directiveScanner.found] to
// obtain the captured list.
//
// The scanner is intentionally line-oriented so the caller can feed it
// incrementally from a stream without buffering the whole response.
type directiveScanner struct {
	inFence    bool
	directives []*directive
	// bodyLines collects the body for the currently active directive.
	bodyLines []string
}

// scanLine processes one assistant-text line. Call exactly once per
// line, preserving the agent's original order and content (no
// trimming).
func (s *directiveScanner) scanLine(line string) {
	// Fence toggle: a line whose trimmed prefix is ``` flips inFence.
	// The fence line itself is treated as body content of the current
	// directive (if any) so the agent's raw markdown is preserved when
	// a later consumer reads the body back out.
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "```") {
		s.inFence = !s.inFence
		if len(s.directives) > 0 {
			s.bodyLines = append(s.bodyLines, line)
		}
		return
	}

	// Directive recognition: only outside fences, only when the first
	// non-whitespace token is /spec-new.
	if !s.inFence && strings.HasPrefix(trimmed, "/spec-new") {
		// Close out the previous directive's body before starting a new
		// one.
		s.finalizeCurrent()
		d := parseDirective(trimmed)
		if d != nil {
			s.directives = append(s.directives, d)
			s.bodyLines = s.bodyLines[:0]
			return
		}
		// If parsing failed, treat the line as plain body content of
		// whatever directive is active (or drop it if none).
	}

	if len(s.directives) > 0 {
		s.bodyLines = append(s.bodyLines, line)
	}
}

// found returns the captured directives, with each directive's
// Body finalized from the accumulated lines. Safe to call multiple
// times; subsequent calls return the same result until [scanLine] is
// invoked again.
func (s *directiveScanner) found() []directive {
	s.finalizeCurrent()
	out := make([]directive, len(s.directives))
	for i, d := range s.directives {
		out[i] = *d
	}
	return out
}

func (s *directiveScanner) finalizeCurrent() {
	if len(s.directives) == 0 {
		return
	}
	last := s.directives[len(s.directives)-1]
	// Trim a single trailing blank line (common before the next
	// directive) but preserve inner blank lines as-is.
	trimmed := s.bodyLines
	for len(trimmed) > 0 && trimmed[len(trimmed)-1] == "" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	last.Body = strings.Join(trimmed, "\n")
	s.bodyLines = s.bodyLines[:0]
}

// parseDirective splits a `/spec-new <path> [k=v ...]` line into a
// [directive]. Returns nil when the line has no path. Unknown keys
// are silently ignored so the grammar can grow without breaking older
// servers.
func parseDirective(line string) *directive {
	// Strip the leading /spec-new token and surrounding whitespace.
	rest := strings.TrimSpace(strings.TrimPrefix(line, "/spec-new"))
	if rest == "" {
		return nil
	}
	tokens := tokenize(rest)
	if len(tokens) == 0 {
		return nil
	}
	d := &directive{Path: tokens[0]}
	for _, tok := range tokens[1:] {
		eq := strings.IndexByte(tok, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(tok[:eq]))
		val := strings.TrimSpace(tok[eq+1:])
		val = strings.TrimPrefix(val, `"`)
		val = strings.TrimSuffix(val, `"`)
		switch key {
		case "title":
			d.Title = val
		case "status":
			d.Status = spec.Status(val)
		case "effort":
			d.Effort = spec.Effort(val)
		}
	}
	return d
}

// tokenize splits a directive argument string on whitespace while
// respecting double-quoted runs so `title="two words"` survives as a
// single token. Escape sequences are not supported — quoted values
// cannot contain a literal double quote.
func tokenize(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			cur.WriteRune(r)
		case !inQuote && (r == ' ' || r == '\t'):
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// assistantLines walks a stream-json NDJSON payload and returns
// the assistant-authored text as an ordered list of lines. Only
// `type: "assistant"` entries contribute; user messages, tool calls,
// and system metadata are ignored. Each text content block is split on
// newlines and concatenated in the order it appeared in the stream.
func assistantLines(raw []byte) []string {
	var lines []string
	for rawLine := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || trimmed[0] != '{' {
			continue
		}
		var obj struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(trimmed), &obj, jsonopt.Read); err != nil {
			continue
		}
		if obj.Type != "assistant" {
			continue
		}
		for _, c := range obj.Message.Content {
			if c.Type != "text" || c.Text == "" {
				continue
			}
			lines = append(lines, strings.Split(c.Text, "\n")...)
		}
	}
	return lines
}

// ErrSpecNotListed means that the spec exists and only its row in
// specs/README.md is missing.
var ErrSpecNotListed = errors.New("specs/README.md could not be updated")

// scaffoldDirective creates the spec that d asks for in the workspace and lists
// it in specs/README.md.
func scaffoldDirective(workspace string, d directive, now time.Time) error {
	if _, err := spec.Scaffold(spec.ScaffoldOptions{
		Folder: workspace,
		Path:   d.Path,
		Title:  d.Title,
		Status: d.Status,
		Effort: d.Effort,
		Body:   d.Body,
		Now:    now,
	}); err != nil {
		return err
	}
	if err := spec.EnsureReadme(workspace, spec.Meta{
		Path:    d.Path,
		Title:   cmp.Or(d.Title, spec.TitleFromFilename(d.Path)),
		Status:  cmp.Or(d.Status, spec.StatusVague),
		Summary: firstSentence(d.Body),
	}); err != nil {
		return errors.Join(ErrSpecNotListed, err)
	}
	return nil
}

// DirectiveProblem tells the user what became of the spec at path when it was
// not created or not listed, and logs the parts that are not for them.
func DirectiveProblem(path string, err error) string {
	switch {
	case errors.Is(err, ErrSpecNotListed):
		slog.Warn("scaffold spec: update specs/README.md", "path", path, "err", err)
		return "Created " + path + ", but " + ErrSpecNotListed.Error() + ". Add the spec to that file by hand."
	case errors.Is(err, spec.ErrNotWritten):
		slog.Warn("scaffold spec", "path", path, "err", err)
		err = spec.ErrNotWritten
	case errors.Is(err, spec.ErrExists):
		return "Couldn't create " + path + ", because this file exists already."
	}
	return "Couldn't create " + path + ": " + err.Error()
}

// firstSentence returns the leading sentence of a markdown body so it
// can be used as the README's "Delivers" column. Sentence boundaries
// are approximated by the first `.`, `!`, `?`, or end-of-line outside
// of a code fence. Returns an empty string when the body has no
// meaningful prose.
func firstSentence(body string) string {
	if body == "" {
		return ""
	}
	inFence := false
	var sentence strings.Builder
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" || strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, "<!--") ||
			strings.HasPrefix(trimmed, "|") {
			// Skip structural lines — we only want prose.
			if sentence.Len() > 0 {
				break
			}
			continue
		}
		for _, r := range trimmed {
			if r == '.' || r == '!' || r == '?' {
				sentence.WriteRune(r)
				return strings.TrimSpace(sentence.String())
			}
			sentence.WriteRune(r)
		}
		if sentence.Len() > 0 {
			break
		}
	}
	return strings.TrimSpace(sentence.String())
}

// resolveUniqueSpecPath returns a spec path whose absolute form under
// `workspace` does not yet exist. If `specPath` collides with an
// existing file, numeric suffixes (`-2`, `-3`, …) are appended to the
// filename stem until a free slot is found. Returns the original path
// unchanged when there is no collision, and gives up after 99 tries.
func resolveUniqueSpecPath(workspace, specPath string) string {
	base := filepath.Base(specPath)
	dir := filepath.Dir(specPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	ext := filepath.Ext(base)
	try := specPath
	for n := 2; n < 100; n++ {
		abs := filepath.Join(workspace, try)
		if _, err := os.Stat(abs); os.IsNotExist(err) {
			return try
		}
		try = filepath.ToSlash(
			filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, n, ext)),
		)
	}
	return try
}

// Reasons why a command does not name a spec that can be created.
var (
	ErrSpecWithoutTitle = errors.New("the command names no title")
	ErrSpecWithoutPath  = errors.New("the command names no path")
)

// CreateNamedSpec creates the spec that a message asks for in its first line,
// /spec-new, as the command /create does. It returns the message without that
// line, so that the agent does not repeat it, and the path of the spec. A
// message that asks for none comes back as it is.
//
// A path that is taken gets a number. An error next to a path is
// ErrSpecNotListed: the spec was created.
func CreateNamedSpec(message, workspace string, now time.Time) (rest, path string, err error) {
	head, rest, _ := strings.Cut(strings.TrimLeft(message, " \t\r\n"), "\n")
	if !strings.HasPrefix(head, "/spec-new") {
		return message, "", nil
	}
	d := parseDirective(head)
	if d == nil {
		return message, "", ErrSpecWithoutPath
	}
	// A title without a letter or digit makes a path without a name.
	if base := filepath.Base(d.Path); strings.TrimSuffix(base, filepath.Ext(base)) == "" {
		return message, "", ErrSpecWithoutTitle
	}
	d.Path = resolveUniqueSpecPath(workspace, d.Path)
	err = scaffoldDirective(workspace, *d, now)
	if err != nil && !errors.Is(err, ErrSpecNotListed) {
		return message, "", err
	}
	return strings.TrimLeft(rest, "\n"), d.Path, err
}

// CreateRequestedSpecs creates the specs that an agent asked for in its output,
// in the workspace. It returns a message for the chat about each that was not
// created, or not listed. One that fails does not stop the others.
func CreateRequestedSpecs(workspace string, raw []byte, focused string, now time.Time) []Message {
	scanner := &directiveScanner{}
	for _, line := range assistantLines(raw) {
		scanner.scanLine(line)
	}
	var problems []Message
	for _, d := range scanner.found() {
		if err := scaffoldDirective(workspace, d, now); err != nil {
			problems = append(problems, Message{
				Role:        "system",
				Content:     DirectiveProblem(d.Path, err),
				Timestamp:   now,
				FocusedSpec: focused,
			})
		}
	}
	return problems
}
