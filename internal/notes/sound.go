// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/speech"
)

// A Sound is what was recorded for a note, and how far it is written down.
//
//ts:export NoteSound
type Sound struct {
	State SoundState `json:"state"`
	Since time.Time  `json:"since,omitzero"` // when the state began
	// Problem is why it is not written down, or a part of it.
	Problem speech.Problem `json:"problem,omitempty"`
	// Seconds is how long all is that was recorded, and Heard how much of it is in the
	// transcript. Both go on to count sound that is deleted.
	Seconds float64 `json:"seconds,omitzero"`
	Heard   float64 `json:"heard,omitzero"`
	// Done is how far the listener is, from 0 to 1.
	Done float64 `json:"done,omitzero"`
	// Missing is how many parts the transcript says it does not have.
	Missing int `json:"missing,omitzero"`
	// Until is when the sound is deleted. Without it, that is up to the person.
	Until *time.Time `json:"until,omitempty"`
}

// A SoundState says what happens to the sound of a note.
//
//ts:export NoteSoundState
type SoundState string

// The states. With the first and the last two nothing happens any more by itself.
const (
	NoSound     SoundState = ""
	Recording   SoundState = "recording"
	Waiting     SoundState = "waiting"   // for its turn to be written down
	Listening   SoundState = "listening" // it is being written down
	SoundFailed SoundState = "failed"    // it was not written down
	SoundKept   SoundState = "kept"
)

// Busy reports whether more of a transcript can come without anybody doing something.
func (s Sound) Busy() bool {
	return s.State == Recording || s.State == Waiting || s.State == Listening
}

// become begins a state.
func (s *Sound) become(state SoundState, why speech.Problem) {
	s.State, s.Problem, s.Since, s.Done, s.Until = state, why, time.Now(), 0, nil
}

// Why something cannot be done with the sound of a note.
var (
	ErrRecording    = errors.New("the note is being recorded")
	ErrNotRecording = errors.New("the recording has ended")
	ErrNoSound      = errors.New("the note has no sound")
	ErrHeard        = errors.New("the sound is written down already")
	ErrSoundPlace   = errors.New("this is no place in a recording")
	ErrSoundLong    = errors.New("the recording is too long")
	ErrSoundFull    = errors.New("there is no more space for the sound")
)

// Record begins to record. call says that the others are recorded apart from the
// microphone. What comes in belongs to the returned recording, and [Folder.Follow] ends
// it when nothing comes any more.
func (f Folder) Record(id string, call bool) (_ Note, recording string, _ error) {
	recording = uuid.NewString()
	n, err := f.change(id, func(n *Note) error {
		switch {
		case n.Broken:
			return ErrRecord // else there would be sound that no note says it has
		case n.IsCopy():
			return ErrNotYours
		case n.Sound.State == Recording:
			return ErrRecording
		}
		t, err := f.readTape(*n)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(f.soundPath(id, ""), 0o700); err != nil {
			return soundError("make the folder for the sound", id, err)
		}
		from := f.recorded(id)
		t.Recording = recording
		t.Takes = append(slices.DeleteFunc(t.Takes, take.empty), take{From: from, To: from, Call: call})
		n.Sound.State, n.Sound.Since = Recording, time.Now()
		return f.writeTape(id, t)
	})
	return n, recording, err
}

// AddSound writes samples of one side of a recording, which begin at a sample counted
// from its beginning. They can come twice and in any order.
func (f Folder) AddSound(id, recording string, side Side, at int64, samples []byte) error {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return err
	}
	t, err := f.readTape(n)
	if err != nil {
		return err
	}
	if n.Sound.State != Recording || recording == "" || t.Recording != recording || len(t.Takes) == 0 {
		return ErrNotRecording
	}
	if !slices.Contains(sides, side) || at < 0 || len(samples)%2 != 0 {
		return ErrSoundPlace
	}
	from := t.Takes[len(t.Takes)-1].From
	if at > longestSound || from+at+int64(len(samples)/2) > longestSound {
		return ErrSoundLong
	}
	return f.writeSound(id, side, from+at, samples)
}

// EndRecording ends the recording with what is there, whichever it is when recording is
// empty. The sound then waits to be written down, and the note to be written up from it.
// When nothing was recorded, the note is as it was before.
func (f Folder) EndRecording(id, recording string) (Note, error) {
	return f.change(id, func(n *Note) error {
		t, err := f.readTape(*n)
		if err != nil {
			return err
		}
		if n.Sound.State != Recording || recording != "" && recording != t.Recording {
			return ErrNotRecording
		}
		t.Recording = ""
		if k := len(t.Takes) - 1; k >= 0 {
			t.Takes[k].To = f.recorded(id)
		}
		t.Takes = slices.DeleteFunc(t.Takes, take.empty)
		n.Sound.Seconds = speech.LengthOf(t.Before + f.recorded(id)).Seconds()
		switch {
		case len(t.Takes) == 0:
			n.Sound.become(NoSound, "")
			return f.removeSound(id)
		case slices.ContainsFunc(t.Takes, func(t take) bool { return !t.Heard }):
			n.Sound.become(Waiting, "")
			n.WriteUp.followsSound()
		default:
			n.Sound.State, n.Sound.Since = SoundKept, time.Now()
		}
		return f.writeTape(id, t)
	})
}

// quiet is how long a recording can be without new sound before it has ended. A tab that
// crashed sends nothing more.
const quiet = 2 * time.Minute

// Follow waits until the recording of a note has ended, and ends it when no more sound
// comes. It reports whether it did that, and not somebody else.
func (f Folder) Follow(ctx context.Context, id string) (ended bool, err error) {
	look := time.NewTicker(time.Second)
	defer look.Stop()
	var last time.Time // when sound was written, by the clock of the disk
	since := time.Now()
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-look.C:
		}
		n, err := f.Read(id)
		if errors.Is(err, ErrNotFound) || err == nil && n.Sound.State != Recording {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if now := f.lastWritten(id); !now.Equal(last) {
			last, since = now, time.Now()
		}
		if time.Since(since) < quiet {
			continue
		}
		_, err = f.EndRecording(id, "")
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotRecording) {
			return false, nil
		}
		return err == nil, err
	}
}

// DeleteSound removes the sound of a note. The transcript stays, and what is not in it is
// lost.
func (f Folder) DeleteSound(id string) (Note, error) {
	return f.change(id, func(n *Note) error {
		switch n.Sound.State {
		case Recording:
			return ErrRecording
		case NoSound:
			return ErrNoSound
		}
		if err := f.removeSound(id); err != nil {
			return err
		}
		if n.Sound.Heard < n.Sound.Seconds {
			n.WriteUp.unplan() // the rest will never be there, and nobody who writes it down says so
		}
		n.Sound.become(NoSound, "")
		n.Sound.Seconds, n.Sound.Missing = n.Sound.Heard, 0
		return nil
	})
}

// DeleteDue removes the sound whose time is over.
func (f Folder) DeleteDue(now time.Time) error {
	changing.Lock()
	all, err := f.all()
	changing.Unlock()
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range all {
		if s := n.Sound; s.State == SoundKept && s.Until != nil && !s.Until.After(now) {
			if _, err := f.DeleteSound(n.ID); err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrNoSound) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// Unfinished returns the notes that were being recorded, and those whose sound was not
// written down yet, when the server ended.
func (f Folder) Unfinished() (recording, waiting []string, _ error) {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.all()
	for _, n := range all {
		switch n.Sound.State {
		case Recording:
			recording = append(recording, n.ID)
		case Waiting, Listening:
			waiting = append(waiting, n.ID)
		}
	}
	return recording, waiting, err
}

// Unheard returns the notes whose sound was kept because nothing was set up that writes it
// down, and that are to be written up from it.
func (f Folder) Unheard() (ids []string, _ error) {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.all()
	for _, n := range all {
		if n.Sound.State == SoundKept && n.Sound.Problem == speech.Nobody && n.WriteUp.State == Planned {
			ids = append(ids, n.ID)
		}
	}
	return ids, err
}
