// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package comments

// Where a comment is. It belongs to what lines of a file say, and not to their number,
// because the file changes, and every computer that has a comment has its own version of it.
//
//   - normalizeLine and LineHash are fixed. Servers keep hashes that computers with other
//     versions have made, so another normalization would lose every comment that is there.
//   - No place is better than a wrong one. A comment whose lines are not found for sure
//     has none.

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"latere.ai/x/wallfacer/internal/speccomment"
)

// How much of what was around the lines of a comment has to be around a place, from 0 to 1.
const (
	// ambiguousThreshold is for one of several places that say the same.
	ambiguousThreshold = 0.6
	// ambiguousMargin is by how much that one has to be better than the next.
	ambiguousMargin = 0.15
	// fuzzyThreshold is for lines that say something else now.
	fuzzyThreshold = 0.8
)

// tellingWords is how many words a line needs to be found by what it says alone, wherever it
// was moved. One such as "return err" can be anywhere.
const tellingWords = 4

// contextWindow is the number of lines on each side that count as what is around a place.
const contextWindow = 3

// normalizeLine applies the frozen normalization the spec mandates before any
// hashing or comparison, so the coordinator and the future git-export path
// compute identical hashes:
//
//  1. strip trailing whitespace,
//  2. collapse runs of internal whitespace to a single space,
//  3. apply Unicode NFC.
//
// Leading whitespace is INTENTIONALLY preserved: indentation is content for
// markdown (a nested list item differs from a top-level one), so collapsing it
// would make distinct lines collide on the same hash. Only runs *between*
// non-space tokens are collapsed. This ordering and behavior are frozen; the
// fixture test guards them.
func normalizeLine(s string) string {
	s = strings.TrimRight(s, " \t\v\f\r\n")

	// Collapse internal whitespace runs to a single space while keeping the
	// leading indentation verbatim. We walk the trimmed string, copying the
	// leading run of spaces/tabs as-is, then collapsing every later whitespace
	// run to one ASCII space.
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		b.WriteByte(s[i])
		i++
	}
	inRun := false
	for ; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\v' || c == '\f' || c == '\r' {
			inRun = true
			continue
		}
		if inRun {
			b.WriteByte(' ')
			inRun = false
		}
		b.WriteByte(c)
	}

	return norm.NFC.String(b.String())
}

// LineHash returns the sha256 hex of the already-normalized line (or the joined
// normalized range for a multi-line anchor). It is exported because it is the
// portability property other code and the future git-export path depend on:
// they must produce the same hash for the same normalized input. Callers pass
// the output of normalizeLine (or normalizeRange); LineHash does not normalize,
// so the normalization step is never accidentally skipped on one path.
func LineHash(normalizedLine string) string {
	sum := sha256.Sum256([]byte(normalizedLine))
	return hex.EncodeToString(sum[:])
}

// bodyLines splits a spec body into lines without a trailing empty element for a
// final newline, so line numbers match what a human sees in an editor.
func bodyLines(body string) []string {
	if body == "" {
		return nil
	}
	lines := strings.Split(body, "\n")
	// A body ending in "\n" yields a trailing "" from Split; drop it so it is
	// not counted as a real (empty) last line.
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

// normalizeRange joins lines [start,end] (1-based, inclusive) after normalizing
// each, with "\n" as the frozen separator. Used for both the LineHash input and
// the ExactText is taken raw separately.
func normalizeRange(lines []string, start, end int) string {
	var parts []string
	for i := start; i <= end; i++ {
		if i >= 1 && i <= len(lines) {
			parts = append(parts, normalizeLine(lines[i-1]))
		}
	}
	return strings.Join(parts, "\n")
}

// Says reports whether the lines of a text are those that somebody sees. How many spaces are
// between two words or at the end of a line does not count.
func Says(text string, at Lines, seen string) bool {
	lines := bodyLines(text)
	return at.From >= 1 && at.From <= at.To && at.To <= len(lines) &&
		normalizeRange(lines, at.From, at.To) == normalizeRange(strings.Split(seen, "\n"), 1, at.To-at.From+1) &&
		strings.Count(seen, "\n") == at.To-at.From
}

// rawRange joins the raw (un-normalized) lines [start,end] (1-based, inclusive)
// with "\n". This is the ExactText snapshot for triage display; it is NOT
// normalized, because triage shows the author exactly what they selected.
func rawRange(lines []string, start, end int) string {
	var parts []string
	for i := start; i <= end; i++ {
		if i >= 1 && i <= len(lines) {
			parts = append(parts, lines[i-1])
		}
	}
	return strings.Join(parts, "\n")
}

// heading is an ATX heading parsed from the body: its level (1..6), text, and
// 1-based line number.
type heading struct {
	level int
	text  string
	line  int
}

// parseHeadings extracts ATX headings (# .. ######) from the body, skipping
// lines inside fenced code blocks. Fences matter: spec bodies embed code blocks
// containing literal '#' lines (struct field comments, shell snippets), and a
// naive "starts with #" scan would inject phantom headings into the section
// path. The same parser is used by ComputeAnchor (build the trail) and
// Reposition (locate the section) so the two never disagree.
func parseHeadings(lines []string) []heading {
	var out []heading
	inFence := false
	var fence string // the fence marker that opened the current block
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		// Toggle fenced-code state on ``` or ~~~ fences. Closing requires the
		// same marker family, matching common markdown behavior closely enough
		// for spec bodies.
		if marker := fenceMarker(trimmed); marker != "" {
			switch {
			case !inFence:
				inFence = true
				fence = marker
			case strings.HasPrefix(trimmed, fence):
				inFence = false
				fence = ""
			}
			continue
		}
		if inFence {
			continue
		}
		if level, text, ok := parseATX(raw); ok {
			out = append(out, heading{level: level, text: text, line: i + 1})
		}
	}
	return out
}

// fenceMarker returns "```" or "~~~" if the trimmed line opens/closes a code
// fence, else "". Only the marker family matters; trailing info strings (e.g.
// "```go") are ignored.
func fenceMarker(trimmed string) string {
	switch {
	case strings.HasPrefix(trimmed, "```"):
		return "```"
	case strings.HasPrefix(trimmed, "~~~"):
		return "~~~"
	default:
		return ""
	}
}

// parseATX parses a single ATX heading line. It requires a space after the run
// of hashes (CommonMark), so "#nothashtag" is not a heading.
func parseATX(raw string) (level int, text string, ok bool) {
	s := strings.TrimLeft(raw, " ")
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n == 0 || n > 6 {
		return 0, "", false
	}
	if n >= len(s) || (s[n] != ' ' && s[n] != '\t') {
		return 0, "", false
	}
	text = strings.TrimSpace(s[n:])
	// Trim an optional closing run of hashes ("## Heading ##").
	text = strings.TrimRight(text, "#")
	text = strings.TrimSpace(text)
	return n, text, true
}

// sectionPathAt returns the heading trail (outermost first) that contains the
// given 1-based line. The H1 document title is excluded: it is redundant with
// the thread's spec_path, and the trail locates a line *within* the document
// (the spec's example gives ["Anchoring", "Anchor fields"] for a line three
// headings deep, dropping the H1). So the trail starts at H2.
func sectionPathAt(headings []heading, line int) []string {
	// Track the current heading at each level; a heading resets all deeper
	// levels (a new H2 ends the previous H2's H3 children).
	var current [7]string // index by level 1..6
	for _, h := range headings {
		if h.line > line {
			break
		}
		current[h.level] = h.text
		for l := h.level + 1; l <= 6; l++ {
			current[l] = ""
		}
	}
	var trail []string
	for l := 2; l <= 6; l++ { // start at H2: the H1 doc title is excluded
		if current[l] != "" {
			trail = append(trail, current[l])
		}
	}
	return trail
}

// Lines are lines of a text, counted from 1, the last one included.
type Lines struct{ From, To int }

func (l Lines) count() int { return l.To - l.From + 1 }

// AnchorOf returns what lines of a text say and what is around them. Lines that the text
// does not have are left out. A text with headings is Markdown: elsewhere a line that begins
// with "#" is a comment, and no part of an outline.
func AnchorOf(text string, at Lines, headings bool) speccomment.Anchor {
	lines := bodyLines(text)
	at.From = max(at.From, 1)
	at.To = min(max(at.To, at.From), len(lines))
	a := speccomment.Anchor{
		LineHash:  LineHash(normalizeRange(lines, at.From, at.To)),
		Prefix:    normalizeRange(lines, max(at.From-contextWindow, 1), at.From-1),
		Suffix:    normalizeRange(lines, at.To+1, min(at.To+contextWindow, len(lines))),
		ExactText: rawRange(lines, at.From, at.To),
		LineHint:  at.From,
	}
	if headings {
		a.SectionPath = sectionPathAt(parseHeadings(lines), at.From)
	}
	return a
}

// AnchorOfSeen returns an anchor for lines that somebody has seen in a text which is not there
// any more. What was around them is not known, so they are found by what they say or not at all.
func AnchorOfSeen(seen string, from int) speccomment.Anchor {
	return speccomment.Anchor{LineHash: LineHash(normalizeRange(strings.Split(seen, "\n"), 1, strings.Count(seen, "\n")+1)), ExactText: seen, LineHint: from}
}

// Find returns where the lines of an anchor are in a text now, or false when that is not
// sure. An anchor is not changed by it: also after several changes it is what the author saw.
//
// Lines that say the same are found by that. When several do, or none, what is around them
// decides, so that a line is found after it was changed.
func Find(text string, a speccomment.Anchor) (Lines, bool) {
	lines := bodyLines(text)
	height := strings.Count(a.ExactText, "\n") + 1
	same := sameLines(lines, a.LineHash, height)
	if slices.Contains(same, a.LineHint) && contextSimilarity(a, lines, a.LineHint, height) == 1 {
		return Lines{a.LineHint, a.LineHint + height - 1}, true // nothing has changed there
	}
	if from, sure := bestOf(same, a, lines, height); sure {
		return Lines{from, from + height - 1}, true
	}
	if at, found := findChanged(lines, a, height); found && a.Prefix+a.Suffix != "" {
		return at, true
	}
	if len(same) == 1 && len(strings.Fields(a.ExactText)) >= tellingWords {
		return Lines{same[0], same[0] + height - 1}, true // moved to somewhere else
	}
	return Lines{}, false
}

// sameLines returns where as many lines begin that have this hash. A selection of several
// lines has one hash, so it is looked for as a whole.
func sameLines(lines []string, hash string, height int) (from []int) {
	for i := 1; i+height-1 <= len(lines); i++ {
		if LineHash(normalizeRange(lines, i, i+height-1)) == hash {
			from = append(from, i)
		}
	}
	return from
}

// bestOf returns the place whose surroundings are those of the anchor, if they are clearly
// more so than at any other.
func bestOf(places []int, a speccomment.Anchor, lines []string, height int) (int, bool) {
	best, score, second := 0, 0.0, 0.0
	for _, from := range places {
		switch s := contextSimilarity(a, lines, from, height); {
		case s > score:
			best, score, second = from, s, score
		case s > second:
			second = s
		}
	}
	return best, best > 0 && score >= ambiguousThreshold && score-second >= ambiguousMargin
}

// mostAdded is by how many lines a changed place can have grown and still be found.
const mostAdded = 40

// findChanged looks in the section of the anchor for lines between those that were around it.
// There may be fewer now, or more. When there are none, the lines were removed.
func findChanged(lines []string, a speccomment.Anchor, height int) (Lines, bool) {
	lo, hi := sectionRange(parseHeadings(lines), a.SectionPath, len(lines))
	above, below := make([]float64, hi+2), make([]float64, hi+2)
	for i := lo; i <= hi+1; i++ {
		above[i], below[i] = alikeAbove(a, lines, i), alikeBelow(a, lines, i)
	}
	var best Lines
	score, tied := 0.0, false
	for from := lo; from <= hi; from++ {
		for to := from - 1; to <= min(hi, from+height+mostAdded); to++ {
			at := Lines{from, to}
			s := (above[from] + below[to+1]) / 2
			switch closer := distance(at.count(), height) - distance(best.count(), height); {
			case s > score, s == score && closer < 0:
				best, score, tied = at, s, false
			case s == score && closer == 0:
				tied = true
			}
		}
	}
	if score < fuzzyThreshold || tied || best.count() == 0 {
		return Lines{}, false
	}
	return best, true
}

func distance(a, b int) int { return max(a-b, b-a) }

// sectionRange returns the inclusive 1-based line span [lo,hi] of the section
// named by the heading trail. It matches the deepest heading whose own trail
// equals the requested trail; if the leaf heading was renamed, it falls back to
// matching the trail prefix (all but the last element), so a renamed leaf does
// not lose its section. When no heading matches, it returns the whole body so
// the fuzzy search still has somewhere to look.
func sectionRange(headings []heading, trail []string, lineCount int) (lo, hi int) {
	if len(trail) == 0 || len(headings) == 0 {
		return 1, lineCount
	}

	idx := matchHeading(headings, trail)
	if idx < 0 && len(trail) > 1 {
		// Tolerate a renamed leaf heading: match the parent trail instead.
		idx = matchHeading(headings, trail[:len(trail)-1])
	}
	if idx < 0 {
		return 1, lineCount
	}

	start := headings[idx]
	lo = start.line
	hi = lineCount
	// The section ends at the next heading of the same or shallower level.
	for j := idx + 1; j < len(headings); j++ {
		if headings[j].level <= start.level {
			hi = headings[j].line - 1
			break
		}
	}
	return lo, hi
}

// matchHeading returns the index of the heading whose section path (its own
// trail) equals trail, or -1. Comparing full trails (not just the leaf text)
// disambiguates two sections that share a leaf name under different parents.
func matchHeading(headings []heading, trail []string) int {
	for i, h := range headings {
		got := sectionPathAt(headings, h.line)
		if equalTrail(got, trail) {
			return i
		}
	}
	return -1
}

func equalTrail(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		// Compare on heading slugs so trivial formatting differences (case,
		// surrounding whitespace) do not break the match; the spec calls for a
		// "heading slug match".
		if slugify(a[i]) != slugify(b[i]) {
			return false
		}
	}
	return true
}

// slugify lowercases and reduces a heading to alphanumerics separated by single
// hyphens, the conventional GitHub-style anchor slug. Used only for trail
// matching tolerance, never for hashing.
func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevHyphen := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevHyphen = false
		default:
			if !prevHyphen && b.Len() > 0 {
				b.WriteByte('-')
				prevHyphen = true
			}
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// contextSimilarity scores how well a candidate line in the current body
// matches the anchor's stored Prefix/Suffix context: the average of what is above
// it and what is below its last line.
func contextSimilarity(a speccomment.Anchor, lines []string, line, rangeLen int) float64 {
	return (alikeAbove(a, lines, line) + alikeBelow(a, lines, line+rangeLen)) / 2
}

// alikeAbove compares what stands above a line with what stood above those of the anchor, and
// alikeBelow what begins at a line with what stood below them.
func alikeAbove(a speccomment.Anchor, lines []string, line int) float64 {
	stored, now := strings.Split(a.Prefix, "\n"), strings.Split(normalizeRange(lines, max(line-contextWindow, 1), line-1), "\n")
	slices.Reverse(stored)
	slices.Reverse(now)
	return alike(stored, now)
}

func alikeBelow(a speccomment.Anchor, lines []string, line int) float64 {
	return alike(strings.Split(a.Suffix, "\n"), strings.Split(normalizeRange(lines, line, min(line+contextWindow-1, len(lines))), "\n"))
}

// alike compares lines, the nearest one first. The nearer a line is, the more it counts,
// because a change often reaches beyond the lines that a comment is on.
func alike(a, b []string) float64 {
	sum := 0.0
	for n := 1; n <= contextWindow; n++ {
		sum += jaccard(strings.Join(a[:min(n, len(a))], "\n"), strings.Join(b[:min(n, len(b))], "\n"))
	}
	return sum / contextWindow
}

// jaccard is the token-level Jaccard similarity of two strings: |intersection|
// / |union| over their whitespace-split token sets. Edge: two empty inputs
// score 1.0 (a top-of-file anchor with no prefix legitimately matches another
// no-prefix position), one-empty-one-not scores 0.0 (otherwise an empty window
// would silently drag the average down and orphan valid anchors).
func jaccard(a, b string) float64 {
	at, bt := tokenSet(a), tokenSet(b)
	if len(at) == 0 && len(bt) == 0 {
		return 1.0
	}
	if len(at) == 0 || len(bt) == 0 {
		return 0.0
	}
	inter := 0
	for tok := range at {
		if _, ok := bt[tok]; ok {
			inter++
		}
	}
	union := len(at) + len(bt) - inter
	return float64(inter) / float64(union)
}

func tokenSet(s string) map[string]struct{} {
	set := make(map[string]struct{})
	for tok := range strings.FieldsSeq(s) {
		set[tok] = struct{}{}
	}
	return set
}
