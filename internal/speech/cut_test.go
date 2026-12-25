// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) {
	speechtest.Main()
	os.Exit(testenv.RunIsolated(m))
}

const second = time.Second

func source(w speech.Wave) speech.Source {
	return speech.Source{Sound: bytes.NewReader(w.Bytes()), Part: speech.Span{To: int64(len(w))}}
}

func cut(t *testing.T, timed bool, waves ...speech.Wave) []speech.Piece {
	t.Helper()
	var sources []speech.Source
	for _, w := range waves {
		sources = append(sources, source(w))
	}
	pieces, err := speech.Cut(sources, timed)
	if err != nil {
		t.Fatal(err)
	}
	return pieces
}

// near reports whether a time is where it should be, within what a cut keeps of the
// silence around a voice.
func near(got, want time.Duration) bool { return (got - want).Abs() <= 250*time.Millisecond }

func wantPieces(t *testing.T, pieces []speech.Piece, want ...[2]time.Duration) {
	t.Helper()
	ok := len(pieces) == len(want)
	for i := 0; ok && i < len(want); i++ {
		ok = near(pieces[i].From(), want[i][0]) && near(pieces[i].To(), want[i][1])
	}
	if !ok {
		for _, p := range pieces {
			t.Logf("a piece of source %d from %s to %s", p.Source, p.From(), p.To())
		}
		t.Errorf("%d pieces, want %v", len(pieces), want)
	}
}

// TestCut_LeavesOutSilence checks that nothing is sent of a time in which nobody speaks,
// whether it is no sound at all or the sound of a room, and that a click is no voice.
func TestCut_LeavesOutSilence(t *testing.T) {
	click := speechtest.Tone(3000, 40*time.Millisecond)
	for name, w := range map[string]speech.Wave{
		"nothing":     nil,
		"muted":       speechtest.Quiet(90 * second),
		"a room":      speechtest.Room(speechtest.Quiet(90*second), -50),
		"a loud room": speechtest.Room(speechtest.Quiet(90*second), -38),
		"unmuted":     speechtest.Join(speechtest.Quiet(30*second), speechtest.Room(speechtest.Quiet(60*second), -50)),
		"clicks":      speechtest.Room(speechtest.Join(speechtest.Quiet(20*second), click, speechtest.Quiet(9*second), click, speechtest.Quiet(9*second)), -60),
	} {
		t.Run(name, func(t *testing.T) { wantPieces(t, cut(t, true, w)) })
	}
}

// TestCut_FindsVoices checks that a voice is found over the sound of a room, also over
// one that gets louder, and with a microphone whose samples are not around 0.
func TestCut_FindsVoices(t *testing.T) {
	said := speechtest.Join(speechtest.Quiet(20*second), speechtest.Tone(300, 3*second), speechtest.Quiet(20*second))
	want := [2]time.Duration{20 * second, 23 * second}
	shifted := speechtest.Room(said, -60)
	for i := range shifted {
		shifted[i] += 2000
	}
	for name, w := range map[string]speech.Wave{
		"no other sound": said, "a room": speechtest.Room(said, -55), "a loud room": speechtest.Room(said, -40), "shifted": shifted,
	} {
		t.Run(name, func(t *testing.T) { wantPieces(t, cut(t, true, w), want) })
	}
	t.Run("a room that gets louder", func(t *testing.T) {
		loud := speechtest.Join(speechtest.Quiet(40*second), speechtest.Tone(300, 3*second), speechtest.Quiet(20*second))
		wantPieces(t, cut(t, true, speechtest.Join(speechtest.Room(said, -65), speechtest.Room(loud, -45))),
			[2]time.Duration{20 * second, 43*second + 43*second}) // one piece holds both
	})
	t.Run("a voice until the end", func(t *testing.T) {
		wantPieces(t, cut(t, true, speechtest.Join(speechtest.Quiet(2*second), speechtest.Tone(300, second))), [2]time.Duration{2 * second, 3 * second})
	})
}

// TestCut_QuietVoice checks that somebody who is far from the microphone is heard, also
// while they speak nearly all the time.
func TestCut_QuietVoice(t *testing.T) {
	word := speechtest.Tone(300, 700*time.Millisecond)
	for i := range word {
		word[i] /= 16
	}
	var w speech.Wave
	for range 40 {
		w = append(w, speechtest.Join(word, speechtest.Quiet(400*time.Millisecond))...)
	}
	pieces := cut(t, true, speechtest.Room(w, -60))
	wantPieces(t, pieces, [2]time.Duration{0, w.Length() - 400*time.Millisecond})
	if len(pieces) == 1 && len(pieces[0].Parts) != 1 {
		t.Errorf("words are lost between %v", pieces[0].Parts)
	}
}

// TestCut_Length checks that a piece is no longer than what a listener takes, that it
// ends at a pause where there is one, and where it is quietest where there is none.
func TestCut_Length(t *testing.T) {
	var talk speech.Wave
	for range 40 {
		talk = append(talk, speechtest.Join(speechtest.Tone(300, 9*second), speechtest.Quiet(second))...)
	}
	pieces := cut(t, true, talk) // 400 seconds
	wantPieces(t, pieces, [2]time.Duration{0, 299 * second}, [2]time.Duration{300 * second, 399 * second})

	hush := speechtest.Tone(300, 100*time.Millisecond)
	for i := range hush {
		hush[i] /= 4
	}
	without := speechtest.Join(speechtest.Tone(300, 250*second), hush, speechtest.Tone(300, 100*second))
	pieces = cut(t, true, without)
	wantPieces(t, pieces, [2]time.Duration{0, 250 * second}, [2]time.Duration{250 * second, 350 * second})
	if pieces[0].To() != pieces[1].From() {
		t.Errorf("sound is lost between %s and %s", pieces[0].To(), pieces[1].From())
	}
}

// TestCut_Untimed checks that a listener that says nothing about times gets pieces whose
// beginning says enough: they are short, and end where somebody else speaks.
func TestCut_Untimed(t *testing.T) {
	tone := func(d time.Duration) speech.Wave { return speechtest.Tone(300, d) }
	quiet := speechtest.Quiet
	me := speechtest.Join(tone(4*second), quiet(second), tone(3*second), quiet(3*second), tone(2*second), quiet(8*second), tone(90*second))
	others := speechtest.Join(quiet(8500*time.Millisecond), tone(2*second), quiet(100*second))
	pieces := cut(t, false, me, others)
	wantPieces(t, pieces,
		[2]time.Duration{0, 8 * second},                                     // over a pause of a second
		[2]time.Duration{8500 * time.Millisecond, 10500 * time.Millisecond}, // the other side
		[2]time.Duration{11 * second, 13 * second},
		[2]time.Duration{21 * second, pieces[3].To()},
		[2]time.Duration{pieces[3].To(), 111 * second})
	if got := pieces[3].To() - pieces[3].From(); got > 61*second || got < 38*second {
		t.Errorf("a piece of %s", got)
	}
	if pieces[1].Source != 1 || pieces[2].Source != 0 {
		t.Error("the pieces are not in the order of time")
	}
	wantPieces(t, cut(t, true, me, others), [2]time.Duration{0, 111 * second}, [2]time.Duration{8500 * time.Millisecond, 10500 * time.Millisecond})
}

// TestCut_Part checks that a part of a recording is cut, and that its times are those of
// the whole.
func TestCut_Part(t *testing.T) {
	w := speechtest.Join(speechtest.Tone(300, 2*second), speechtest.Quiet(8*second), speechtest.Tone(300, 2*second), speechtest.Quiet(8*second), speechtest.Tone(300, 2*second))
	pieces, err := speech.Cut([]speech.Source{{Sound: bytes.NewReader(w.Bytes()), Part: speech.Span{From: 5 * speech.Rate, To: 15 * speech.Rate}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	wantPieces(t, pieces, [2]time.Duration{10 * second, 12 * second})
}

func TestCut_UnreadableSound(t *testing.T) {
	broken := struct{ failing }{}
	if _, err := speech.Cut([]speech.Source{{Sound: broken, Part: speech.Span{To: speech.Rate}}}, true); !errors.Is(err, iotest.ErrTimeout) {
		t.Errorf("got %v", err)
	}
	w := speechtest.Tone(300, 2*second)
	if _, err := speech.Hear(context.Background(), nil, broken, cut(t, true, w)[0], speech.Hint{}); !errors.Is(err, iotest.ErrTimeout) {
		t.Errorf("got %v", err)
	}
}

type failing struct{}

func (failing) ReadAt([]byte, int64) (int, error) { return 0, iotest.ErrTimeout }

func TestHeader(t *testing.T) {
	h := speech.Header(16000)
	if len(h) != speech.HeaderSize || !strings.HasPrefix(string(h), "RIFF") || string(h[8:16]) != "WAVEfmt " || string(h[36:40]) != "data" {
		t.Fatalf("the header is %q", h)
	}
	le := func(at int) int { return int(h[at]) | int(h[at+1])<<8 | int(h[at+2])<<16 | int(h[at+3])<<24 }
	if le(4) != 36+32000 || le(24) != 16000 || le(28) != 32000 || le(40) != 32000 || le(20) != 1|1<<16 || le(32) != 2|16<<16 {
		t.Errorf("the header is %v", h)
	}
}
