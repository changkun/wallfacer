// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

// A listener answers with one of its answers after the other, the last one for ever.
type listener struct {
	answers []answer
	asked   int
	heard   []speech.Wave
}

type answer struct {
	lines []speech.Line
	err   error
}

func (l *listener) Timed() bool { return true }

func (l *listener) Listen(_ context.Context, w speech.Wave, _ speech.Hint) ([]speech.Line, error) {
	a := l.answers[min(l.asked, len(l.answers)-1)]
	l.asked++
	l.heard = append(l.heard, w)
	return slices.Clone(a.lines), a.err
}

func problem(p speech.Problem) answer {
	return answer{err: &speech.Error{Problem: p, Err: errors.New("no")}}
}

// TestHear_Times checks that a line has its time in the recording, although the silence
// before it was not sent.
func TestHear_Times(t *testing.T) {
	w := speechtest.Join(speechtest.Quiet(30*second), speechtest.Tone(300, 2*second), speechtest.Quiet(60*second), speechtest.Tone(500, 2*second))
	pieces := cut(t, true, w)
	l := &listener{answers: []answer{{lines: []speech.Line{
		{At: 200 * time.Millisecond, Text: " First."}, {At: 1200 * time.Millisecond, Text: " Then."},
		{At: 3200 * time.Millisecond, Text: " Later."}, {At: 60 * second, Text: " After the end."},
	}}}}
	lines, err := speech.Hear(t.Context(), l, bytes.NewReader(w.Bytes()), pieces[0], speech.Hint{})
	if err != nil {
		t.Fatal(err)
	}
	want := []speech.Line{{At: 30 * second, Text: "First."}, {At: 31 * second, Text: "Then."}, {At: 92 * second, Text: "Later."}, {At: 94 * second, Text: "After the end."}}
	if !slices.EqualFunc(lines, want, func(a, b speech.Line) bool { return a.Text == b.Text && near(a.At, b.At) }) {
		t.Errorf("got %v, want %v", lines, want)
	}
	if got := l.heard[0].Length(); got > 6*second {
		t.Errorf("%s of sound were sent for 4 seconds of voice", got)
	}
}

// TestHear_Sentences checks what is made of the lines of a model: what nobody said is
// left out, and a sentence is one line.
func TestHear_Sentences(t *testing.T) {
	w := speechtest.Tone(300, 100*second)
	for name, c := range map[string]struct {
		lines []speech.Line
		want  []string
	}{
		"sounds":      {[]speech.Line{{Text: " [BLANK_AUDIO]"}, {Text: "(applause)"}, {Text: " *coughs* "}, {Text: "♪ la ♪"}, {Text: "..."}, {Text: ""}}, []string{"♪ la ♪"}},
		"a sentence":  {[]speech.Line{{Text: " We ship"}, {Text: " on Friday."}, {Text: " Good."}}, []string{"We ship on Friday.", "Good."}},
		"no spaces":   {[]speech.Line{{Text: "金曜日に"}, {Text: "出します。"}, {Text: "はい。"}}, []string{"金曜日に出します。", "はい。"}},
		"a part (so)": {[]speech.Line{{Text: " It is (as you know) done."}}, []string{"It is (as you know) done."}},
		"no end":      {[]speech.Line{{Text: " and"}, {At: 20 * second, Text: " and"}, {At: 40 * second, Text: " and"}}, []string{"and and", "and"}},
		"a number":    {[]speech.Line{{Text: " 42"}}, []string{"42"}},
	} {
		t.Run(name, func(t *testing.T) {
			lines, err := speech.Hear(t.Context(), &listener{answers: []answer{{lines: c.lines}}}, bytes.NewReader(w.Bytes()), cut(t, true, w)[0], speech.Hint{})
			var got []string
			for _, l := range lines {
				got = append(got, l.Text)
			}
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// TestHear_TriesAgain checks that a problem that can pass is tried again, and one that
// stays is not.
func TestHear_TriesAgain(t *testing.T) {
	w := speechtest.Tone(300, 2*second)
	piece := cut(t, true, w)[0]
	well := answer{lines: []speech.Line{{Text: " Yes."}}}
	for name, c := range map[string]struct {
		answers []answer
		asked   int
		problem speech.Problem // "" when it works in the end
	}{
		"away for a moment": {[]answer{problem(speech.Unreachable), problem(speech.Limited), well}, 3, ""},
		"away":              {[]answer{problem(speech.Unreachable)}, 5, speech.Unreachable},
		"another error":     {[]answer{{err: errors.New("no")}}, 5, speech.Failed},
		"a wrong key":       {[]answer{problem(speech.Refused)}, 1, speech.Refused},
		"no model":          {[]answer{problem(speech.NoModel)}, 1, speech.NoModel},
		"sound it refuses":  {[]answer{problem(speech.Unfit)}, 1, speech.Unfit},
		"too long":          {[]answer{problem(speech.TookLong)}, 1, speech.TookLong},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &listener{answers: c.answers}
				start := time.Now()
				lines, err := speech.Hear(t.Context(), l, bytes.NewReader(w.Bytes()), piece, speech.Hint{})
				if l.asked != c.asked || (c.problem == "") != (err == nil) || err != nil && speech.ProblemOf(err) != c.problem {
					t.Errorf("asked %d times, %v, %v", l.asked, lines, err)
				}
				if took := time.Since(start); took > 90*second || c.asked == 5 && took < 40*second {
					t.Errorf("it took %s", took)
				}
			})
		})
	}
}

func TestHear_Stopped(t *testing.T) {
	w := speechtest.Tone(300, 2*second)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	l := &listener{answers: []answer{{}}}
	if _, err := speech.Hear(ctx, l, bytes.NewReader(w.Bytes()), cut(t, true, w)[0], speech.Hint{}); !errors.Is(err, context.Canceled) || l.asked != 0 {
		t.Errorf("asked %d times, %v", l.asked, err)
	}
}

// TestText checks what somebody says in place of typing: one text without times, a
// sentence of its own when nobody says anything, and no second try.
func TestText(t *testing.T) {
	said := speechtest.Join(speechtest.Quiet(second), speechtest.Tone(300, second))
	l := &listener{answers: []answer{{lines: []speech.Line{{Text: " Fix the"}, {Text: " login."}, {Text: " Then test it."}}}}}
	if text, err := speech.Text(t.Context(), l, said, speech.Hint{}); err != nil || text != "Fix the login. Then test it." {
		t.Errorf("got %q, %v", text, err)
	}
	l = &listener{answers: []answer{{lines: []speech.Line{{Text: " [BLANK_AUDIO]"}}}}}
	for name, w := range map[string]speech.Wave{"silence": speechtest.Quiet(3 * second), "no words": said, "nothing": nil} {
		if text, err := speech.Text(t.Context(), l, w, speech.Hint{}); speech.ProblemOf(err) != speech.Silent {
			t.Errorf("%s: got %q, %v", name, text, err)
		}
	}
	l = &listener{answers: []answer{problem(speech.Unreachable)}}
	if _, err := speech.Text(t.Context(), l, said, speech.Hint{}); speech.ProblemOf(err) != speech.Unreachable || l.asked != 1 {
		t.Errorf("asked %d times, %v", l.asked, err)
	}
}
