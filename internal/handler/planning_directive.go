// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// Directive is a single /spec-new request extracted from the planning
// agent's output stream. Path is required; Title/Status/Effort default
// in [spec.Scaffold]. Body holds every non-directive line the agent
// emitted after the directive line, up to the next directive or the
// end of the turn — appended to the scaffolded file as its content.
type Directive struct {
	Path   string
	Title  string
	Status spec.Status
	Effort spec.Effort
	Body   string
}

// DirectiveScanner turns an assistant-text stream (already split into
// lines) into a slice of [Directive] values. It tracks fenced-block
// state so code samples that quote the grammar do not trigger spurious
// scaffolds. Call [DirectiveScanner.ScanLine] for every line in the
// order the agent emitted them, then [DirectiveScanner.Directives] to
// obtain the captured list.
//
// The scanner is intentionally line-oriented so the caller can feed it
// incrementally from a stream without buffering the whole response.
type DirectiveScanner struct {
	inFence    bool
	directives []*Directive
	// bodyLines collects the body for the currently active directive.
	bodyLines []string
}

// ScanLine processes one assistant-text line. Call exactly once per
// line, preserving the agent's original order and content (no
// trimming).
func (s *DirectiveScanner) ScanLine(line string) {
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

// Directives returns the captured directives, with each directive's
// Body finalized from the accumulated lines. Safe to call multiple
// times; subsequent calls return the same result until [ScanLine] is
// invoked again.
func (s *DirectiveScanner) Directives() []Directive {
	s.finalizeCurrent()
	out := make([]Directive, len(s.directives))
	for i, d := range s.directives {
		out[i] = *d
	}
	return out
}

func (s *DirectiveScanner) finalizeCurrent() {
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
// [Directive]. Returns nil when the line has no path. Unknown keys
// are silently ignored so the grammar can grow without breaking older
// servers.
func parseDirective(line string) *Directive {
	// Strip the leading /spec-new token and surrounding whitespace.
	rest := strings.TrimSpace(strings.TrimPrefix(line, "/spec-new"))
	if rest == "" {
		return nil
	}
	tokens := tokenize(rest)
	if len(tokens) == 0 {
		return nil
	}
	d := &Directive{Path: tokens[0]}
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

// extractAssistantLines walks a stream-json NDJSON payload and returns
// the assistant-authored text as an ordered list of lines. Only
// `type: "assistant"` entries contribute; user messages, tool calls,
// and system metadata are ignored. Each text content block is split on
// newlines and concatenated in the order it appeared in the stream.
func extractAssistantLines(raw []byte) []string {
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

var (
	// errSpecNotWritten covers the reasons that are only for the log: they name
	// paths and system calls.
	errSpecNotWritten = errors.New("the file could not be written")
	// errSpecNotListed means that the spec exists and only its row in
	// specs/README.md is missing.
	errSpecNotListed = errors.New("specs/README.md could not be updated")
)

// scaffoldDirective creates one spec file with the agent-authored body after
// its frontmatter and lists it in specs/README.md. `workspace` is the absolute
// workspace root; the directive's Path is relative to it (and must start with
// `specs/<track>/`). It returns the absolute path of the spec, also together
// with errSpecNotListed. [directiveProblem] puts an error into words for the
// chat.
func scaffoldDirective(workspace string, d Directive, now time.Time) (string, error) {
	if workspace == "" {
		return "", fmt.Errorf("no workspace configured")
	}
	// Validate the relative path using the same rules as [spec.Scaffold]
	// so errors surface the familiar message ("must be under a track
	// directory, e.g. specs/local/my-feature.md").
	if err := spec.ValidateSpecPath(d.Path); err != nil {
		return "", err
	}
	abs := filepath.Join(workspace, d.Path)
	if _, err := os.Stat(abs); err == nil {
		return "", fmt.Errorf("%s already exists", d.Path)
	} else if !os.IsNotExist(err) {
		return "", errors.Join(errSpecNotWritten, err)
	}

	status := d.Status
	if status == "" {
		status = spec.StatusVague
	}
	if !slices.Contains(spec.ValidStatuses(), status) {
		return "", fmt.Errorf("invalid status %q", d.Status)
	}
	effort := d.Effort
	if effort == "" {
		effort = spec.EffortMedium
	}
	if !slices.Contains(spec.ValidEfforts(), effort) {
		return "", fmt.Errorf("invalid effort %q", d.Effort)
	}
	title := d.Title
	if title == "" {
		title = spec.TitleFromFilename(d.Path)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	content := spec.RenderSkeleton(title, status, effort, spec.ResolveAuthor(), nil, now) + directiveBody(d.Body)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", errors.Join(errSpecNotWritten, err)
	}
	if err := atomicfile.Write(abs, []byte(content), 0o644); err != nil {
		return "", errors.Join(errSpecNotWritten, err)
	}
	if err := spec.EnsureReadme(workspace, spec.Meta{
		Path:    d.Path,
		Title:   title,
		Status:  status,
		Summary: firstSentence(d.Body),
	}); err != nil {
		return abs, errors.Join(errSpecNotListed, err)
	}
	return abs, nil
}

// directiveProblem tells the user what became of the spec at path when
// scaffoldDirective returned err, and logs the parts that are not for them.
func directiveProblem(path string, err error) string {
	switch {
	case errors.Is(err, errSpecNotListed):
		slog.Warn("scaffold spec: update specs/README.md", "path", path, "err", err)
		return "Created " + path + ", but " + errSpecNotListed.Error() + ". Add the spec to that file by hand."
	case errors.Is(err, errSpecNotWritten):
		slog.Warn("scaffold spec", "path", path, "err", err)
		err = errSpecNotWritten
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

// directiveBody returns the agent's body as it follows the skeleton, which ends
// in placeholder sections: after a blank line, and ending in a newline.
func directiveBody(body string) string {
	if body == "" {
		return ""
	}
	if !strings.HasPrefix(body, "\n") {
		body = "\n" + body
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body
}

// resolveUniqueSpecPath returns a spec path whose absolute form under
// `workspace` does not yet exist. If `specPath` collides with an
// existing file, numeric suffixes (`-2`, `-3`, …) are appended to the
// filename stem until a free slot is found. Returns the original path
// unchanged when there is no collision, and gives up after 99 tries.
func resolveUniqueSpecPath(workspace, specPath string) string {
	if workspace == "" {
		return specPath
	}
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

// applySlashSpecNew checks whether a slash-expanded user prompt begins
// with a `/spec-new ...` line. If so, it scaffolds the spec on the
// server (without waiting for the agent to echo the directive) and
// returns the leftover prompt with the directive line stripped, plus
// the scaffolded spec path to thread through as the focused spec.
//
// On a scaffold error the path is empty and the directive line stays in the
// prompt. An error next to a path means that the spec was created and only its
// row in specs/README.md is missing.
//
// When the prompt does not start with a `/spec-new` line, returns the
// prompt unchanged, an empty scaffolded path, and a nil error.
func applySlashSpecNew(prompt, workspace string, now time.Time) (string, string, error) {
	head, rest, _ := strings.Cut(prompt, "\n")
	first := strings.TrimSpace(head)
	if !strings.HasPrefix(first, "/spec-new") {
		return prompt, "", nil
	}
	directive := parseDirective(first)
	if directive == nil || directive.Path == "" {
		return prompt, "", fmt.Errorf("invalid /spec-new directive: %q", first)
	}
	// Reject a directive whose filename has no stem — typically the
	// result of `/create` with no title argument (the slug helper
	// returns "" so the template produces `specs/local/.md`).
	base := filepath.Base(directive.Path)
	if strings.TrimSuffix(base, filepath.Ext(base)) == "" {
		return prompt, "", fmt.Errorf("empty spec title (slug resolves to nothing)")
	}
	directive.Path = resolveUniqueSpecPath(workspace, directive.Path)
	_, err := scaffoldDirective(workspace, *directive, now)
	if err != nil && !errors.Is(err, errSpecNotListed) {
		return prompt, "", errors.New(directiveProblem(directive.Path, err))
	}
	// Strip the directive line from the prompt the agent sees so its
	// response can't accidentally re-trigger the scanner on echo.
	return strings.TrimLeft(rest, "\n"), directive.Path, err
}

// processDirectives runs each captured [Directive] against a workspace.
// Returns one [agentsession.Message] per directive with a problem, for the
// thread history; one that went through produces no message.
//
// Errors are reported but never bubbled up — a failed directive must
// not block subsequent directives, nor prevent the agent's raw
// response from being appended to the conversation log.
func processDirectives(workspace string, dirs []Directive, focused string, now time.Time) []agentsession.Message {
	if len(dirs) == 0 {
		return nil
	}
	var out []agentsession.Message
	for _, d := range dirs {
		if _, err := scaffoldDirective(workspace, d, now); err != nil {
			out = append(out, agentsession.Message{
				Role:        "system",
				Content:     directiveProblem(d.Path, err),
				Timestamp:   now,
				FocusedSpec: focused,
			})
		}
	}
	return out
}
