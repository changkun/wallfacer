// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package speech writes down what is said.
//
// A [Listener] does the work: a program on this computer or a service. This package
// brings the sound into the form that both do well with. [Cut] leaves out what is silent,
// because a model for speech makes sentences of silence, and cuts the rest at pauses.
// [Hear] has one piece written down and says when in the recording each line was said.
//
// [Settings] is what the person chose. Nothing is chosen for them.
package speech

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Rate is how many samples a second of sound has.
const Rate = 16000

// A Wave is sound in one channel with [Rate] samples a second.
type Wave []int16

// Length is how long the sound is.
func (w Wave) Length() time.Duration { return LengthOf(int64(len(w))) }

// LengthOf is how long so many samples are.
func LengthOf(samples int64) time.Duration {
	return time.Duration(samples) * time.Second / Rate
}

func samplesIn(d time.Duration) int64 {
	return int64(d.Round(time.Second/Rate) * Rate / time.Second)
}

// WaveOf reads samples of 16 bits that begin with their lower byte, as a browser sends
// them and a WAV file has them. An odd byte at the end is left out.
func WaveOf(raw []byte) Wave {
	w := make(Wave, len(raw)/2)
	for i := range w {
		w[i] = int16(binary.LittleEndian.Uint16(raw[2*i:])) //nolint:gosec // the bits of a signed number
	}
	return w
}

// HeaderSize is how many bytes a WAV file has before its samples.
const HeaderSize = 44

// Header is the beginning of a WAV file with that many samples.
func Header(samples int64) []byte {
	const perSample = 2
	size := uint32(samples * perSample) //nolint:gosec // a recording ends hours before 4 GB
	h := make([]byte, 0, HeaderSize)
	h = append(h, "RIFF"...)
	h = binary.LittleEndian.AppendUint32(h, size+HeaderSize-8)
	h = append(h, "WAVEfmt "...)
	h = binary.LittleEndian.AppendUint32(h, 16) // of what follows until "data"
	h = binary.LittleEndian.AppendUint16(h, 1)  // plain samples
	h = binary.LittleEndian.AppendUint16(h, 1)  // channel
	h = binary.LittleEndian.AppendUint32(h, Rate)
	h = binary.LittleEndian.AppendUint32(h, Rate*perSample)
	h = binary.LittleEndian.AppendUint16(h, perSample)
	h = binary.LittleEndian.AppendUint16(h, 8*perSample)
	h = append(h, "data"...)
	return binary.LittleEndian.AppendUint32(h, size)
}

// Bytes are the samples as [WaveOf] reads them.
func (w Wave) Bytes() []byte {
	raw := make([]byte, 0, 2*len(w))
	for _, s := range w {
		raw = binary.LittleEndian.AppendUint16(raw, uint16(s)) //nolint:gosec // the bits of a signed number
	}
	return raw
}

// file is the sound as a WAV file.
func (w Wave) file() []byte { return append(Header(int64(len(w))), w.Bytes()...) }

// A Hint helps to write down correctly.
type Hint struct {
	Language string   // as in "en"; empty when the listener finds it out
	Words    []string // names and terms that can come up
}

// A Line is what was said from a moment on.
type Line struct {
	At   time.Duration
	Text string
}

// A Listener writes down what is said in a piece of sound.
type Listener interface {
	// Listen returns the lines with their times from the beginning of the sound. The
	// text is as the model wrote it, with the spaces at its ends. An error is an
	// [*Error] when more is known than that it did not work.
	Listen(ctx context.Context, sound Wave, hint Hint) ([]Line, error)
	// Timed reports whether the times of the lines are known. Without them, Listen
	// returns one line at 0, and [Cut] makes the pieces short.
	Timed() bool
}

// A Problem is why nothing was written down.
//
//ts:export SpeechProblem
type Problem string

// The problems.
const (
	Nobody      Problem = "nobody"      // nothing is chosen that writes down
	NoProgram   Problem = "no_program"  // whisper-cli is not where it should be
	NoModel     Problem = "no_model"    // its model is not
	NoAddress   Problem = "no_address"  // the service that is chosen has no address yet
	Unreachable Problem = "unreachable" // the service gives no answer
	Refused     Problem = "refused"     // it does not take the key
	NotThere    Problem = "not_there"   // it does not know the address or the model
	Limited     Problem = "limited"     // it takes no more for now, or the account is used up
	Unfit       Problem = "unfit"       // it does not take this piece of sound
	TookLong    Problem = "too_long"
	Silent      Problem = "silent" // nobody says anything
	Failed      Problem = "failed"
)

// An Error is a problem with what is known about it.
type Error struct {
	Problem Problem
	Err     error
}

func (e *Error) Error() string { return "speech: " + e.Err.Error() }

func (e *Error) Unwrap() error { return e.Err }

func problem(p Problem, format string, args ...any) error {
	return &Error{Problem: p, Err: fmt.Errorf(format, args...)}
}

// ProblemOf returns why something was not written down.
func ProblemOf(err error) Problem {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Problem
	}
	return Failed
}

// Lasts reports whether other sound would have the same problem until the person has
// changed something.
func (p Problem) Lasts() bool {
	switch p {
	case Nobody, NoProgram, NoModel, NoAddress, Refused, NotThere:
		return true
	}
	return false
}
