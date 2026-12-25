// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"latere.ai/x/wallfacer/internal/speech"
)

// A Playback is the sound of a note as one WAV file with both sides in it.
type Playback struct {
	*io.SectionReader

	At    time.Time // when the last of it was recorded
	sound *openSound
}

// Close ends the playback.
func (p *Playback) Close() error {
	p.sound.close()
	return nil
}

// Play returns the sound of a note while there is any. The caller closes it.
func (f Folder) Play(id string) (*Playback, error) {
	n, err := f.Read(id)
	if err != nil {
		return nil, err
	}
	if n.Sound.State == NoSound {
		return nil, ErrNoSound
	}
	sound, err := f.openSound(id)
	if err != nil {
		return nil, err
	}
	m := mixed{sides: sound.samples}
	for _, s := range m.sides {
		m.samples = max(m.samples, s.Size()/2)
	}
	if m.samples == 0 {
		sound.close()
		return nil, ErrNoSound
	}
	return &Playback{SectionReader: io.NewSectionReader(m, 0, speech.HeaderSize+2*m.samples), At: f.lastWritten(id), sound: sound}, nil
}

// mixed is a WAV file with the sum of both sides, which is made while it is read.
type mixed struct {
	sides   [2]*io.SectionReader
	samples int64
}

func (m mixed) ReadAt(p []byte, off int64) (int, error) {
	n := 0
	if off < speech.HeaderSize {
		n = copy(p, speech.Header(m.samples)[off:])
		off += int64(n)
	}
	if n == len(p) {
		return n, nil
	}
	// A request can begin and end in the middle of a sample.
	first := (off - speech.HeaderSize) / 2
	last := min(m.samples, (off-speech.HeaderSize+int64(len(p)-n)+1)/2)
	if first >= last {
		return n, io.EOF
	}
	raw, err := m.sum(first, last)
	if err != nil {
		return n, err
	}
	n += copy(p[n:], raw[(off-speech.HeaderSize)%2:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// sum returns the samples of both sides together, as they are in a file.
func (m mixed) sum(first, last int64) ([]byte, error) {
	sum := make([]int32, last-first)
	raw := make([]byte, 2*len(sum))
	for _, side := range m.sides {
		n, err := side.ReadAt(raw, 2*first)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read the sound: %w", err)
		}
		for i, s := range speech.WaveOf(raw[:n]) {
			sum[i] += int32(s)
		}
	}
	w := make(speech.Wave, len(sum))
	for i, s := range sum {
		w[i] = int16(min(math.MaxInt16, max(math.MinInt16, s))) //nolint:gosec // it was brought into the range
	}
	return w.Bytes(), nil
}

var _ io.ReadSeekCloser = (*Playback)(nil)
