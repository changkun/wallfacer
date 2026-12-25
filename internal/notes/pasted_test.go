// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/notes"
)

func at(seconds int) time.Duration { return time.Duration(seconds) * time.Second }

// TestParseTranscript checks the forms in which Zoom, Google Meet and Teams write down
// what was said.
func TestParseTranscript(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []notes.Line
	}{
		"Zoom .vtt": {
			"WEBVTT\r\n\r\n1\r\n00:00:05.120 --> 00:00:07.000\r\nAnna Smith: We ship\r\n\r\n2\r\n00:00:07.000 --> 00:00:09.000\r\nAnna Smith: on Friday.\r\n\r\n3\r\n01:00:12.000 --> 01:00:14.500\r\nBen: OK & done.\r\n",
			[]notes.Line{{At: at(5), Speaker: "Anna Smith", Text: "We ship on Friday."}, {At: at(3612), Speaker: "Ben", Text: "OK & done."}},
		},
		"Teams .vtt": {
			"WEBVTT\n\n5a1f/12-0\n00:00:05.120 --> 00:00:07.000 align:start position:0%\n<v Smith, Anna>We ship\non <i>Friday</i>.</v>\n\nNOTE a comment\n\n5a1f/13-0\n00:00:07.200 --> 00:00:09.000\n<v Ben>OK &amp; done.</v> <v Carl>Fine.</v>\n",
			[]notes.Line{{At: at(5), Speaker: "Smith, Anna", Text: "We ship on Friday."}, {At: at(7), Speaker: "Ben", Text: "OK & done."}, {At: at(7), Speaker: "Carl", Text: "Fine."}},
		},
		".srt": {
			"\ufeff1\n00:00:05,120 --> 00:00:07,000\nAnna: We ship\non Friday.\n\n2\n00:00:12,000 --> 00:00:14,000\nBen: OK.\n",
			[]notes.Line{{At: at(5), Speaker: "Anna", Text: "We ship on Friday."}, {At: at(12), Speaker: "Ben", Text: "OK."}},
		},
		"without names": {
			"1\n00:05 --> 00:07\nWe ship\n\n2\n00:07 --> 00:09\non Friday.\n",
			[]notes.Line{{At: at(5), Text: "We ship on Friday."}},
		},
		"Zoom .txt": {
			"[Anna Smith] 10:02:11\nWe ship on Friday.\n\n[Ben] 10:03:11\nOK.\nDone.\n",
			[]notes.Line{{At: 0, Speaker: "Anna Smith", Text: "We ship on Friday."}, {At: at(60), Speaker: "Ben", Text: "OK. Done."}},
		},
		"Meet": {
			"Planning - Transcript\n00:00:00\n\nAnna Smith: We ship on Friday.\nBen: OK.\n00:05:00\nAnna Smith: At 10:30: the call.\nIt is short.\n",
			[]notes.Line{
				{At: notes.Untimed, Text: "Planning - Transcript"}, {At: 0, Speaker: "Anna Smith", Text: "We ship on Friday."}, {At: 0, Speaker: "Ben", Text: "OK."},
				{At: at(300), Speaker: "Anna Smith", Text: "At 10:30: the call. It is short."},
			},
		},
		"Teams .docx, copied": {
			"Anna Smith   0:05\nWe ship on Friday.\n\nBen\t1:02:12\n\nOK.\n",
			[]notes.Line{{At: at(5), Speaker: "Anna Smith", Text: "We ship on Friday."}, {At: at(3732), Speaker: "Ben", Text: "OK."}},
		},
		"time of the day": {
			"Anna  11:59 AM\nWe ship.\nBen  12:01 PM\nOK.\nAnna  1:01 PM\nBye.\n",
			[]notes.Line{{At: 0, Speaker: "Anna", Text: "We ship."}, {At: at(120), Speaker: "Ben", Text: "OK."}, {At: at(3720), Speaker: "Anna", Text: "Bye."}},
		},
		"time first": {
			"[00:05] Anna: We ship.\n(0:01:05) - Ben: OK.\n",
			[]notes.Line{{At: at(5), Speaker: "Anna", Text: "We ship."}, {At: at(65), Speaker: "Ben", Text: "OK."}},
		},
		"Chinese": {
			"王小明：我们星期五发布。\n李华: 好的。\n",
			[]notes.Line{{At: notes.Untimed, Speaker: "王小明", Text: "我们星期五发布。"}, {At: notes.Untimed, Speaker: "李华", Text: "好的。"}},
		},
		"prose": {
			"we met at 10:30.\nLet us meet at 10:30\nSee https://example.com/a: it is there.\n",
			[]notes.Line{{At: notes.Untimed, Text: "we met at 10:30."}, {At: notes.Untimed, Text: "Let us meet at 10:30"}, {At: notes.Untimed, Text: "See https://example.com/a: it is there."}},
		},
	} {
		got, err := notes.ParseTranscript(c.text)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", name, err, got, c.want)
		}
	}
}

// TestParseTranscript_WordInFrontOfAColon checks that a word that is there once in a long
// text is no person, and that its sentence is kept.
func TestParseTranscript_WordInFrontOfAColon(t *testing.T) {
	var b strings.Builder
	for i := range 20 {
		fmt.Fprintf(&b, "%s: Number %d.\n", []string{"Anna", "Ben"}[i%2], i)
	}
	lines, err := notes.ParseTranscript(b.String() + "Look: it works.\n")
	if last := lines[len(lines)-1]; err != nil || last.Speaker != "" || last.Text != "Look: it works." {
		t.Errorf("the last line is %+v, %v", last, err)
	}
}

// TestParseTranscript_Refused checks what is no transcript.
func TestParseTranscript_Refused(t *testing.T) {
	for text, want := range map[string]error{
		strings.Repeat("a", notes.LongestTranscript+1): notes.ErrTooLong,
		"PK\x03\x04 a document of Word":                notes.ErrNotText,
		"%PDF-1.7":                                     notes.ErrNotText,
		"a\x00b":                                       notes.ErrNotText,
		"WEBVTT\n\n00:00:01.000 --> 00:00:02.000\n\n":  notes.ErrNoWords,
		" \n": notes.ErrNoWords,
	} {
		if _, err := notes.ParseTranscript(text); !errors.Is(err, want) {
			t.Errorf("%.20q gives %v, want %v", text, err, want)
		}
	}
}
