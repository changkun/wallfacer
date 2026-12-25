// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// LongestTranscript is how many bytes of text a transcript may have. That is what is said
// in more than a day.
const LongestTranscript = 2 << 20

// Why a text is no transcript.
var (
	ErrTooLong = errors.New("the transcript is too long")
	ErrNotText = errors.New("the transcript is not text")
	ErrNoWords = errors.New("nothing is said in the transcript")
)

// ParseTranscript reads what another program wrote down: subtitles (.vtt and .srt) or
// plain text, as Zoom, Google Meet and Teams write them. A line that has no form that is
// known is kept as it is.
func ParseTranscript(text string) ([]Line, error) {
	switch {
	case len(text) > LongestTranscript:
		return nil, ErrTooLong
	case strings.HasPrefix(text, "PK\x03\x04"), strings.HasPrefix(text, "%PDF"), strings.ContainsRune(text, 0), !utf8.ValidString(text):
		return nil, ErrNotText
	}
	text = strings.NewReplacer("\ufeff", "", "\r\n", "\n", "\r", "\n", "\u00a0", " ", "\u200e", "", "\u200f", "").Replace(text)
	pieces := parseText
	if cueTime.MatchString(text) {
		pieces = parseCues
	}
	said := together(pieces(text))
	if len(said) == 0 {
		return nil, ErrNoWords
	}
	return said, nil
}

// A piece is a line as another program wrote it.
type piece struct {
	Line
	guessed bool // the speaker is a word in front of a colon
}

// longestTogether is how long a line can become from pieces of what one person says.
const longestTogether = 400

// manyPieces is how many pieces a text has at least before a word that is in front of a
// colon once, as in "Look: it works", is no name.
const manyPieces = 20

// together makes one line of the pieces that one person says without a pause. Subtitles
// are cut every few words.
func together(pieces []piece) []Line {
	times := map[string]int{}
	for _, p := range pieces {
		times[p.Speaker]++
	}
	var lines []Line
	for _, p := range pieces {
		l := p.Line
		if p.guessed && len(pieces) >= manyPieces && times[l.Speaker] == 1 {
			l.Speaker, l.Text = "", l.Speaker+": "+l.Text
		}
		l.Speaker, l.Text = oneLine(l.Speaker), oneLine(l.Text)
		if l.Text == "" {
			continue
		}
		k := len(lines) - 1
		if k >= 0 && lines[k].Speaker == l.Speaker && (l.Speaker != "" || l.At >= 0) && len(lines[k].Text)+len(l.Text) < longestTogether {
			lines[k].Text += " " + l.Text
			continue
		}
		lines = append(lines, l)
	}
	return lines
}

const timePattern = `\d{1,3}:\d{2}(?::\d{2})?(?:[.,]\d{1,3})?`

var (
	// cueTime is the line above each subtitle.
	cueTime = regexp.MustCompile(`(?m)^[ \t]*(` + timePattern + `)[ \t]*-->[ \t]*` + timePattern + `.*$`)
	voice   = regexp.MustCompile(`<v(?:\.[^ \t>]*)?[ \t]+([^>]+)>`)
	tag     = regexp.MustCompile(`</?[a-zA-Z0-9][^>]*>`)
)

// parseCues reads subtitles. Everything from one time to the next empty line is said
// then, and all else, such as a number or a comment, is left out.
func parseCues(text string) []piece {
	var pieces []piece
	for _, k := range cueTime.FindAllStringSubmatchIndex(text, -1) {
		said, _, _ := strings.Cut(strings.TrimPrefix(text[k[1]:], "\n"), "\n\n")
		at := timeOf(text[k[2]:k[3]])
		pieces = append(pieces, piecesOfCue(at, said)...)
	}
	return pieces
}

// piecesOfCue reads one subtitle. Two people can speak in one.
func piecesOfCue(at time.Duration, said string) []piece {
	plain := func(s string) string { return html.UnescapeString(tag.ReplaceAllString(s, "")) }
	if voices := voice.FindAllStringSubmatchIndex(said, -1); voices != nil {
		pieces := make([]piece, len(voices))
		for i, v := range voices {
			end := len(said)
			if i+1 < len(voices) {
				end = voices[i+1][0]
			}
			pieces[i].Line = Line{At: at, Speaker: html.UnescapeString(said[v[2]:v[3]]), Text: plain(said[v[1]:end])}
		}
		return pieces
	}
	var pieces []piece
	for part := range strings.SplitSeq(plain(said), "\n") {
		name, words := speakerOf(part)
		if k := len(pieces) - 1; k >= 0 && name == "" {
			pieces[k].Text += " " + words
			continue
		}
		pieces = append(pieces, piece{Line{At: at, Speaker: name, Text: words}, name != ""})
	}
	return pieces
}

var (
	timeAlone = regexp.MustCompile(`^[\[(]?(` + timePattern + `)[\])]?$`)
	timeFirst = regexp.MustCompile(`^[\[(]?(` + timePattern + `)[\])]?[ \t]+(?:[-–][ \t]+)?(.+)$`)
	// nameAndTime is a line above what somebody says, as in "Anna Smith   0:05" and in
	// "[Anna Smith] 10:02:11". With one space it could be the end of a sentence.
	nameAndTime = regexp.MustCompile(`^(?:\[([^\]]+)\][ \t]+|(.+?)(?:\t|[ \t]{2})[ \t]*)[\[(]?(` + timePattern + `)[\])]?(?:[ \t]*([AaPp][Mm]))?$`)
)

// parseText reads plain text, in which each program puts the names and the times
// elsewhere.
func parseText(text string) []piece {
	var pieces []piece
	now := piece{At: Untimed} // who speaks, and since when
	said, ofDay := false, false
	for row := range strings.SplitSeq(text, "\n") {
		row = strings.TrimSpace(row)
		if row == "" {
			if said {
				now.Speaker, now.guessed = "", false
			}
			continue
		}
		if m := timeAlone.FindStringSubmatch(row); m != nil {
			now, said = piece{At: timeOf(m[1])}, false
			continue
		}
		if m := nameAndTime.FindStringSubmatch(row); m != nil && isName(m[1]+m[2]) {
			now, said = piece{At: timeOf(m[3]), Speaker: m[1] + m[2]}, false
			ofDay = ofDay || m[1] != "" || m[4] != ""
			if m[4] != "" && strings.Count(m[3], ":") == 1 {
				now.At *= 60 // hours and minutes
			}
			continue
		}
		if m := timeFirst.FindStringSubmatch(row); m != nil {
			now.At, row = timeOf(m[1]), m[2]
		}
		if name, words := speakerOf(row); name != "" {
			now.Speaker, now.guessed, row = name, true, words
		}
		now.Text, said = row, true
		pieces = append(pieces, now)
	}
	if ofDay {
		sinceTheFirst(pieces)
	}
	return pieces
}

// sinceTheFirst turns times of the day into times from the beginning. Behind twelve they
// can begin again.
func sinceTheFirst(pieces []piece) {
	first := Untimed
	for i := range pieces {
		at := &pieces[i].At
		if *at < 0 {
			continue
		}
		if first < 0 {
			first = *at
		}
		for *at -= first; *at < 0; {
			*at += 12 * time.Hour
		}
	}
}

// speakerOf takes a name in front of a colon off what is said.
func speakerOf(row string) (name, words string) {
	row = strings.TrimSpace(row)
	name, words, found := strings.Cut(strings.Replace(row, "：", ": ", 1), ":")
	name = strings.Trim(name, "* ")
	if !found || !isName(name) || words != "" && !strings.ContainsAny(words[:1], " \t*") {
		return "", row
	}
	return name, strings.TrimSpace(strings.TrimLeft(words, "* "))
}

// isName reports whether a text can be the name of a speaker, such as "Anna Smith",
// "Speaker 1", "+49 170 1234567" or "王小明". A sentence is none.
func isName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > 60 || len(strings.Fields(s)) > 6 || strings.ContainsAny(s, "?!;\"") {
		return false
	}
	first, _ := utf8.DecodeRuneInString(s)
	return !unicode.IsLower(first) && (unicode.IsLetter(first) || unicode.IsDigit(first) || first == '+' || first == '@')
}
