// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"time"
)

// How sound is cut. Everything is in samples.
const (
	frame = Rate / 50 // what is measured at once

	shortest = 5 * frame     // of a voice; less is a click
	breath   = Rate * 6 / 10 // a pause that does not end what somebody says
	margin   = Rate / 5      // what is kept before and behind a voice

	longest = 5 * 60 * Rate // of a piece
	between = Rate / 2      // the silence that takes the place of a longer one in a piece
	fewest  = Rate * 3 / 2  // of a piece; whisper reads nothing that is shorter than a second

	// A listener that gives no times gets less at once, because the beginning of the
	// piece is the only time that there is.
	longestUntimed = 60 * Rate
	pauseUntimed   = 5 * Rate // ends a piece
	turnUntimed    = Rate     // so does somebody else who speaks for this long meanwhile
)

// How loud a voice is, in dB below the loudest sound that there can be.
const (
	silence  = -100 // no sound at all, as from a microphone that is muted
	quietest = -70  // of a room
	loudest  = -45  // of a room; what is louder all the time is taken for speech
	above    = 9    // by this much a voice is louder than the room
)

// A Span is a part of a recording, in samples.
type Span struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

func (s Span) length() int64 { return s.To - s.From }

// A Source is a part of the sound of one side. Sound has samples as [WaveOf] reads them
// and may end before the part does.
type Source struct {
	Sound io.ReaderAt
	Part  Span
}

// A Piece is a part of a source that is written down at once, without the silence in it.
type Piece struct {
	Source int    `json:"source"` // which of those that were cut
	Parts  []Span `json:"parts"`  // where somebody speaks
}

// From is when the piece begins.
func (p Piece) From() time.Duration { return LengthOf(p.Parts[0].From) }

// To is when it ends.
func (p Piece) To() time.Duration { return LengthOf(p.Parts[len(p.Parts)-1].To) }

// Is reports whether both are the same part of the same source.
func (p Piece) Is(q Piece) bool { return p.Source == q.Source && slices.Equal(p.Parts, q.Parts) }

// Cut finds what is said in sources that were recorded at the same time and cuts it at
// pauses. The pieces are in the order in which they begin.
func Cut(sources []Source, timed bool) ([]Piece, error) {
	voices := make([][]Span, len(sources))
	for i, s := range sources {
		loud, err := levels(s.Sound, s.Part)
		if err != nil {
			return nil, fmt.Errorf("speech: measure the sound: %w", err)
		}
		voices[i] = voicesIn(loud)
		most := int64(longest)
		if !timed {
			most = longestUntimed
		}
		voices[i] = divided(voices[i], loud, most)
		for k := range voices[i] {
			voices[i][k].From += s.Part.From
			voices[i][k].To += s.Part.From
		}
	}
	var pieces []Piece
	for i := range sources {
		others := slices.Concat(slices.Delete(slices.Clone(voices), i, i+1)...)
		pieces = append(pieces, gathered(i, voices[i], others, timed)...)
	}
	slices.SortStableFunc(pieces, func(a, b Piece) int { return cmp.Compare(a.From(), b.From()) })
	return pieces, nil
}

// levels returns how loud each frame of a part is.
func levels(sound io.ReaderAt, part Span) ([]float64, error) {
	loud := make([]float64, 0, max(0, part.length()/frame))
	r := io.NewSectionReader(sound, 2*part.From, 2*part.length())
	buf := make([]byte, 2*frame*200)
	for {
		n, err := io.ReadFull(r, buf)
		for rest := WaveOf(buf[:n]); len(rest) > 0; rest = rest[min(frame, len(rest)):] {
			loud = append(loud, level(rest[:min(frame, len(rest))]))
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return loud, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// level is how much the samples move around their mean, which is not 0 for every
// microphone.
func level(w Wave) float64 {
	var sum, squares float64
	for _, s := range w {
		v := float64(s) / math.MaxInt16
		sum += v
		squares += v * v
	}
	mean := sum / float64(len(w))
	return max(silence, 10*math.Log10(squares/float64(len(w))-mean*mean+1e-12))
}

// voicesIn returns where somebody speaks, by the level of each frame.
func voicesIn(loud []float64) []Span {
	var voices []Span
	voiced := int64(0) // frames of the last voice
	end := func() {
		if len(voices) > 0 && voiced*frame < shortest {
			voices = voices[:len(voices)-1]
		}
	}
	const perBlock = 50 // the room is measured each second
	for first := 0; first < len(loud); first += perBlock {
		limit := room(loud, first) + above
		for i := first; i < min(first+perBlock, len(loud)); i++ {
			if loud[i] <= limit {
				continue
			}
			from := int64(i) * frame
			if n := len(voices) - 1; n >= 0 && from-voices[n].To <= breath {
				voices[n].To = from + frame
				voiced++
				continue
			}
			end()
			voices = append(voices, Span{from, from + frame})
			voiced = 1
		}
	}
	end()
	whole := int64(len(loud)) * frame
	for i := range voices {
		voices[i] = Span{max(0, voices[i].From-margin), min(whole, voices[i].To+margin)}
	}
	return voices
}

// room returns how loud it is around a frame when nobody speaks: also somebody who
// speaks without a pause is quiet for a moment between the words.
func room(loud []float64, at int) float64 {
	const around = 500 // frames before and behind, 10 seconds each
	near := slices.Clone(loud[max(0, at-around):min(len(loud), at+around)])
	near = slices.DeleteFunc(near, func(l float64) bool { return l <= silence })
	if len(near) == 0 {
		return quietest
	}
	slices.Sort(near)
	return min(loudest, max(quietest, near[len(near)*15/100]))
}

// divided cuts what is longer than most where it is quietest.
func divided(voices []Span, loud []float64, most int64) []Span {
	const around = 5 // frames
	var all []Span
	for _, v := range voices {
		for v.length() > most {
			best, quiet := v.From+most, math.Inf(1)
			for at := v.From + most*2/3; at < v.From+most; at += frame {
				k := at / frame
				sum := 0.0
				for _, l := range loud[k-around : min(k+around, int64(len(loud)))] {
					sum += l
				}
				if sum < quiet {
					best, quiet = at, sum
				}
			}
			all = append(all, Span{v.From, best})
			v.From = best
		}
		all = append(all, v)
	}
	return all
}

// gathered makes pieces of the voices of one source.
func gathered(source int, voices, others []Span, timed bool) []Piece {
	var pieces []Piece
	length := int64(0) // of the last one
	for _, v := range voices {
		n := len(pieces) - 1
		full := n < 0 || length+between+v.length() > longest
		if !timed && !full {
			pause := Span{samplesIn(pieces[n].To()), v.From}
			full = length+between+v.length() > longestUntimed || pause.length() > pauseUntimed || speaks(others, pause)
		}
		if full {
			pieces = append(pieces, Piece{Source: source, Parts: []Span{v}})
			length = v.length()
			continue
		}
		pieces[n].Parts = append(pieces[n].Parts, v)
		length += between + v.length()
	}
	return pieces
}

// speaks reports whether one of the voices takes a turn in a pause.
func speaks(voices []Span, pause Span) bool {
	return slices.ContainsFunc(voices, func(v Span) bool {
		return min(v.To, pause.To)-max(v.From, pause.From) >= turnUntimed
	})
}

// load reads the sound of a piece from its source.
func (p Piece) load(sound io.ReaderAt) (Wave, error) {
	var w Wave
	for i, part := range p.Parts {
		if i > 0 {
			w = append(w, make(Wave, between)...)
		}
		raw := make([]byte, 2*part.length())
		n, err := sound.ReadAt(raw, 2*part.From)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("speech: read a piece of the sound: %w", err)
		}
		w = append(w, WaveOf(raw[:n])...)
	}
	return append(w, make(Wave, max(0, fewest-len(w)))...), nil
}

// at returns when in the recording something was said that has this time in the piece.
func (p Piece) at(in time.Duration) time.Duration {
	rest := samplesIn(in)
	for _, part := range p.Parts {
		if rest < part.length() {
			return LengthOf(part.From + max(0, rest))
		}
		rest -= part.length() + between
	}
	return p.To()
}
