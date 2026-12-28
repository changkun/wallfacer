// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speccomment

import (
	"encoding/json/v2"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// What a thread that a team shares can have. The coordinator passes a thread on as one frame,
// and a frame that is too large ends the connection of everybody who gets it. A computer asks
// [Thread.CanBegin] and [Thread.Admit] to tell its person at once, and the coordinator asks
// them again, because a computer can have an earlier version.
const (
	LongestText   = 20_000    // letters of one comment
	LongestLines  = 20_000    // letters of the lines that a thread is on
	LargestThread = 512 << 10 // bytes of a thread in a frame

	// leftForAgents are the bytes of a thread that people do not fill. An agent answers what
	// they said before, and cannot begin another thread for it.
	leftForAgents = 64 << 10
	// stamped is more bytes than what the coordinator adds to a thread or a comment.
	stamped = 1 << 10
	// shortestCut is to how many letters a text is cut at least.
	shortestCut = 100
)

// leftOut ends a text that was cut.
const leftOut = "\n\n(The rest is left out, because it is too long.)"

// Why something cannot be said in a thread.
var (
	ErrTextTooLong  = errors.New("the text of the comment is too long")
	ErrLinesTooLong = errors.New("the lines of the comment, or those around them, are too long")
	ErrThreadFull   = errors.New("the thread has no room for the comment")
)

// CanBegin reports why a person cannot begin t, or nil. It takes t as the computer sends it.
func (t Thread) CanBegin() error {
	root, _ := t.Root()
	switch {
	case utf8.RuneCountInString(root.Body) > LongestText:
		return ErrTextTooLong
	case utf8.RuneCountInString(t.Anchor.ExactText) > LongestLines || Size(t) > LargestThread-leftForAgents-stamped:
		return ErrLinesTooLong
	}
	return nil
}

// Admit returns a comment as it can be added to t. It takes c as the computer sends it. What a
// person says is refused when it is too long: they can say it shorter, or in another thread. An
// answer of an agent is cut instead, because nobody is there to write it again, and refused only
// when nothing of it fits.
func (t Thread) Admit(c Comment) (Comment, error) {
	t, fits := t.Cut()
	room := LargestThread - Size(t) - stamped
	switch {
	case !fits:
		return c, ErrThreadFull
	case c.Agent:
		text := c.Body
		for most := LongestText; most >= shortestCut; most /= 2 {
			if c.Body = cut(text, most); Size(c) <= room {
				return c, nil
			}
		}
		return c, ErrThreadFull
	case utf8.RuneCountInString(c.Body) > LongestText:
		return c, ErrTextTooLong
	case Size(c) > room-leftForAgents:
		return c, ErrThreadFull
	}
	return c, nil
}

// Fits reports whether t goes into a frame as it is.
func (t Thread) Fits() bool { return Size(t) <= LargestThread }

// Cut returns t as it goes into a frame, with its texts cut as far as that needs. It is for what
// was stored before there were limits. It is false for a thread that has so many comments that
// they do not go into a frame without their texts either.
func (t Thread) Cut() (Thread, bool) {
	for most := LongestText; !t.Fits(); most /= 2 {
		if most < shortestCut {
			return Thread{}, false
		}
		a := &t.Anchor
		a.ExactText, a.Prefix, a.Suffix = cut(a.ExactText, most), cut(a.Prefix, most), cut(a.Suffix, most)
		t.Comments = slices.Clone(t.Comments)
		for i := range t.Comments {
			t.Comments[i].Body = cut(t.Comments[i].Body, most)
		}
	}
	return t, true
}

// Keeps reports whether c is what somebody has said as text, also when it was cut.
func (c Comment) Keeps(text string) bool {
	begins, wasCut := strings.CutSuffix(c.Body, leftOut)
	return c.Body == text || wasCut && strings.HasPrefix(text, begins)
}

// Shorten returns what an agent says about a comment, cut when it is longer than one can be.
func Shorten(text string) string { return cut(text, LongestText) }

// cut returns a text with so many letters at most, and leftOut as the last of them when there
// were more. So a text that was cut stays as it is when it is cut again.
func cut(text string, most int) string {
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	begins := string([]rune(text)[:most-len(leftOut)])
	return strings.TrimRightFunc(begins, unicode.IsSpace) + leftOut
}

// Size returns how many bytes v has in a frame. What cannot be written has more than any frame.
func Size(v any) int {
	b, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		return math.MaxInt32
	}
	return len(b)
}
