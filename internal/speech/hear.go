// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"latere.ai/x/pkg/retry"
)

// again is how a piece is tried again. A service that takes only so many requests a
// minute takes the last of them.
var again = retry.Policy{MaxAttempts: 5, Base: 4 * time.Second, Max: 40 * time.Second}

// Hear has a piece written down that [Cut] made of a source with this sound. The times
// of the lines are those of the recording. It tries more than once when that can help.
func Hear(ctx context.Context, l Listener, sound io.ReaderAt, p Piece, hint Hint) ([]Line, error) {
	w, err := p.load(sound)
	if err != nil {
		return nil, err
	}
	var lines []Line
	if err := retry.Do(ctx, again, func(ctx context.Context) error {
		var err error
		lines, err = l.Listen(ctx, w, hint)
		if why := ProblemOf(err); err != nil && (why.Lasts() || why == Unfit || why == TookLong) {
			return retry.Stop(err)
		}
		return err
	}); err != nil {
		return nil, err
	}
	for i := range lines {
		lines[i].At = p.at(lines[i].At)
	}
	return sentences(lines), nil
}

// Text has something short written down that somebody said to have it as text.
func Text(ctx context.Context, l Listener, sound Wave, hint Hint) (string, error) {
	raw := bytes.NewReader(sound.Bytes())
	pieces, err := Cut([]Source{{Sound: raw, Part: Span{To: int64(len(sound))}}}, true)
	if err != nil {
		return "", err
	}
	var said []string
	for _, p := range pieces {
		w, err := p.load(raw)
		if err != nil {
			return "", err
		}
		// Somebody waits for it, and can say it again.
		lines, err := l.Listen(ctx, w, hint)
		if err != nil {
			return "", err
		}
		for _, line := range sentences(lines) {
			said = append(said, line.Text)
		}
	}
	if len(said) == 0 {
		return "", problem(Silent, "nobody says anything in %s", sound.Length())
	}
	return strings.Join(said, " "), nil
}

// notSaid is what models write for sounds: [BLANK_AUDIO], (music), *laughs* and notes.
var notSaid = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\*[^*]*\*|[♪♫]`)

func isSaid(text string) bool {
	return strings.ContainsFunc(notSaid.ReplaceAllString(text, ""), func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// longestLine ends a line of somebody who never ends a sentence, or whose language the
// model writes without a point.
const longestLine = 30 * time.Second

// sentences leaves out what nobody said, and joins what was cut inside of a sentence.
func sentences(lines []Line) []Line {
	var all []Line
	for _, l := range lines {
		if !isSaid(l.Text) {
			continue
		}
		if n := len(all) - 1; n >= 0 && !isWhole(all[n].Text) && l.At-all[n].At < longestLine {
			all[n].Text += l.Text
			continue
		}
		all = append(all, l)
	}
	for i := range all {
		all[i].Text = strings.Join(strings.Fields(all[i].Text), " ")
	}
	return all
}

// isWhole reports whether a text ends as a sentence does.
func isWhole(text string) bool {
	last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(text, " \n\"'”’»)"))
	return strings.ContainsRune(".!?…。！？", last)
}
