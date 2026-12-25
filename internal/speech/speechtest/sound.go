// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package speechtest has sound that is computed, and stand-ins for whisper-cli and for a
// service, which write down which tones they hear.
package speechtest

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/speech"
)

// Tone is a voice at a frequency.
func Tone(hz float64, d time.Duration) speech.Wave {
	w := make(speech.Wave, int(d.Seconds()*speech.Rate))
	for i := range w {
		w[i] = int16(9000 * math.Sin(2*math.Pi*hz*float64(i)/speech.Rate))
	}
	return w
}

// Quiet is a time in which there is no sound at all.
func Quiet(d time.Duration) speech.Wave { return make(speech.Wave, int(d.Seconds()*speech.Rate)) }

// Room adds the sound of a room, at a level in dB, to what is said in it.
func Room(w speech.Wave, level float64) speech.Wave {
	r := rand.New(rand.NewPCG(1, 2))
	loud := math.MaxInt16 * math.Pow(10, level/20)
	in := make(speech.Wave, len(w))
	for i, s := range w {
		in[i] = int16(float64(s) + loud*r.NormFloat64())
	}
	return in
}

// Join puts sounds behind each other.
func Join(parts ...speech.Wave) speech.Wave {
	var w speech.Wave
	for _, p := range parts {
		w = append(w, p...)
	}
	return w
}

// heard returns a line for each tone in the sound, as in "Tone 440.".
func heard(w speech.Wave) []speech.Line {
	const step, loud, pause = speech.Rate / 100, 3000, 12 // a pause in steps
	var lines []speech.Line
	start, end := -1, -1 // of the tone, in steps
	finish := func() {
		if start >= 0 {
			tone := w[start*step : (end+1)*step]
			lines = append(lines, speech.Line{At: time.Duration(start) * 10 * time.Millisecond, Text: fmt.Sprintf(" Tone %d.", hertz(tone))})
		}
		start = -1
	}
	for i := range len(w) / step {
		most := int16(0)
		for _, s := range w[i*step : (i+1)*step] {
			most = max(most, s)
		}
		if most > loud {
			if start < 0 {
				start = i
			}
			end = i
		} else if start >= 0 && i-end > pause {
			finish()
		}
	}
	finish()
	return lines
}

// hertz is the frequency of a tone, to the next ten.
func hertz(w speech.Wave) int {
	crossed := 0
	for i := 1; i < len(w); i++ {
		if w[i-1] < 0 && w[i] >= 0 {
			crossed++
		}
	}
	return int(math.Round(float64(crossed)/w.Length().Seconds()/10)) * 10
}

// textOf is what a listener says that knows no times.
func textOf(lines []speech.Line) string {
	var text strings.Builder
	for _, l := range lines {
		text.WriteString(l.Text)
	}
	return text.String()
}
