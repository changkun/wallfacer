// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"path"
	"strconv"
	"strings"

	"latere.ai/x/pkg/sanitize"
)

// buildPlanCommitMessage assembles the final commit message from either the
// agent's output (preferred) or a deterministic fallback, then appends the
// Plan-Round trailer. Sanitizes the agent output because in practice the
// commit agent sometimes ignores the "no prose, no fences" instruction and
// wraps the real message in explanation — without this the preamble would
// end up glued to the subject line (see `buildPlanCommitMessage_Sanitizes*`
// tests). If the agent forgot the `(plan)` scope, ensurePlanScope splices
// it in.
func buildPlanCommitMessage(agentMsg, agentSummary, primary string, n int, threadID string) string {
	agentMsg = sanitizeAgentCommitMessage(agentMsg)

	var body string
	var subject string
	useAgent := false
	if agentMsg != "" {
		if i := strings.IndexByte(agentMsg, '\n'); i >= 0 {
			subject = strings.TrimSpace(agentMsg[:i])
			body = strings.TrimSpace(agentMsg[i+1:])
		} else {
			subject = strings.TrimSpace(agentMsg)
		}
		// The agent's first line must actually look like a commit subject.
		// When it doesn't (prose, blank, or garbage) the deterministic path
		// is strictly safer than splicing `(plan):` onto arbitrary text.
		if validCommitSubjectRe.MatchString(subject) {
			subject = ensurePlanScope(subject, primary)
			useAgent = true
		}
	}
	if !useAgent {
		// Deterministic fallback: derive subject from the planner's
		// response text and the primary path.
		s, b := planCommitSubjectBody(agentSummary, primary)
		subject = primary + planCommitScope + ": " + s
		body = b
	}

	msg := subject
	if body != "" {
		msg += "\n\n" + body
	}
	msg += "\n\n" + planRoundTrailerPrefix + strconv.Itoa(n)
	if threadID != "" {
		msg += "\n" + planThreadTrailerPrefix + threadID
	}
	return msg
}

// sanitizeAgentCommitMessage strips preamble, fenced code blocks, and
// trailing commentary that the commit agent sometimes emits despite being
// told not to. Preference order:
//
//  1. If a ``` fenced block is present, use its content (the agent almost
//     always puts the real message inside one when it also writes prose).
//  2. Otherwise drop every line before the first scope-prefixed subject.
//  3. If neither heuristic applies, return the trimmed input unchanged and
//     let buildPlanCommitMessage's validator decide whether to fall back.
func sanitizeAgentCommitMessage(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if m := fencedBlockRe.FindStringSubmatch(raw); m != nil {
		if inner := strings.TrimSpace(m[1]); inner != "" {
			return inner
		}
	}
	lines := strings.Split(raw, "\n")
	for i, l := range lines {
		if validCommitSubjectRe.MatchString(strings.TrimSpace(l)) {
			return strings.TrimSpace(strings.Join(lines[i:], "\n"))
		}
	}
	return raw
}

// ensurePlanScope inserts `(plan)` before the colon in a `<path>: <rest>`
// subject when the agent forgot to do it. If the subject doesn't parse as
// scope-prefixed at all, falls back to `<primary>(plan): <subject>`.
func ensurePlanScope(subject, primary string) string {
	if strings.Contains(subject, planCommitScope+":") {
		return subject
	}
	if m := planSubjectScopeRe.FindStringSubmatch(subject); m != nil {
		return m[1] + planCommitScope + ": " + m[2]
	}
	return primary + planCommitScope + ": " + subject
}

// primaryPlanPath returns the longest directory prefix shared by files, or
// "specs" when there is none.
func primaryPlanPath(files []string) string {
	if len(files) == 0 {
		return "specs"
	}
	dir := fileDir(files[0])
	for _, f := range files[1:] {
		dir = commonPathPrefix(dir, fileDir(f))
		if dir == "" {
			return "specs"
		}
	}
	if dir == "" {
		return "specs"
	}
	return dir
}

func fileDir(p string) string {
	d := path.Dir(p)
	if d == "." || d == "" || d == "/" {
		return "specs"
	}
	return d
}

func commonPathPrefix(a, b string) string {
	ap := strings.Split(a, "/")
	bp := strings.Split(b, "/")
	i := 0
	for i < len(ap) && i < len(bp) && ap[i] == bp[i] {
		i++
	}
	return strings.Join(ap[:i], "/")
}

// planCommitSubjectBody extracts an imperative subject and descriptive body
// from the agent's raw response text. The subject picks the first
// content-bearing line, skipping markdown frontmatter delimiters, headings,
// and fenced code blocks. The body is the raw text wrapped at 72 columns
// and capped at roundBodyMax runes.
func planCommitSubjectBody(raw, primary string) (subject, body string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallbackPlanSubject(primary), ""
	}

	subject = firstMeaningfulLine(raw)
	if subject == "" {
		subject = fallbackPlanSubject(primary)
	}
	subject = sanitize.TruncateTrimRight(subject, roundSubjectMax, " \t,;:-")

	body = wrapParagraphs(raw, roundBodyWrap)
	body = sanitize.TruncateTrimRight(body, roundBodyMax, " \t,;:-")
	return subject, body
}

// firstMeaningfulLine walks raw line-by-line and returns the first line that
// contains actual content. Skips: blank lines, fenced code blocks (``` … ```),
// YAML frontmatter blocks (--- … ---) when they lead the text, and bare
// "---" horizontal rules elsewhere. Heading markers are stripped but the
// heading text is kept; markdown emphasis/code punctuation is removed.
func firstMeaningfulLine(raw string) string {
	lines := strings.Split(raw, "\n")
	i := 0
	// Skip leading blank lines so frontmatter detection sees the first
	// "---" even when the agent prepended whitespace.
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	// Drop a leading frontmatter block if present.
	if i < len(lines) && strings.TrimSpace(lines[i]) == "---" {
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "---" {
			j++
		}
		if j < len(lines) {
			i = j + 1 // skip the closing ---
		}
	}
	inFence := false
	for ; i < len(lines); i++ {
		trim := strings.TrimSpace(lines[i])
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if trim == "---" {
			continue // bare horizontal rule
		}
		if strings.HasPrefix(trim, "#") {
			trim = strings.TrimSpace(strings.TrimLeft(trim, "#"))
			if trim == "" {
				continue
			}
		}
		return stripMarkdownDecoration(trim)
	}
	return ""
}

// stripMarkdownDecoration removes emphasis and inline-code punctuation that
// would otherwise show up verbatim in a commit subject (e.g. `**bold**` →
// `bold`). It intentionally does not touch link text since `[text](url)`
// usually conveys meaning the reader wants preserved.
func stripMarkdownDecoration(s string) string {
	for _, c := range []string{"**", "__", "`"} {
		s = strings.ReplaceAll(s, c, "")
	}
	return strings.TrimSpace(s)
}

// fallbackPlanSubject picks a safe, imperative subject when the agent's
// response was empty or had no content-bearing line. Uses the basename of
// the derived primary path so the reader can still guess the epic at a
// glance.
func fallbackPlanSubject(primary string) string {
	base := path.Base(primary)
	if base == "" || base == "." || base == "specs" {
		return "update spec files"
	}
	return "update " + base
}

// wrapParagraphs word-wraps each paragraph in s at the given column width.
// Paragraph boundaries (blank lines) are preserved. Lines longer than the
// column width with no internal whitespace (e.g. URLs) are left intact.
func wrapParagraphs(s string, cols int) string {
	if cols <= 0 {
		return s
	}
	var out strings.Builder
	for i, para := range strings.Split(s, "\n\n") {
		if i > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(wrapLine(strings.TrimSpace(para), cols))
	}
	return out.String()
}

func wrapLine(s string, cols int) string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var out strings.Builder
	line := words[0]
	for _, w := range words[1:] {
		if len(line)+1+len(w) > cols {
			out.WriteString(line)
			out.WriteByte('\n')
			line = w
			continue
		}
		line += " " + w
	}
	out.WriteString(line)
	return out.String()
}
