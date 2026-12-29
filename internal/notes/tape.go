// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/diskfull"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/speech"
)

// longestSound is how much sound a note can have, in samples: 8 hours.
const longestSound = 8 * 60 * 60 * speech.Rate

// A Side is where sound comes from.
type Side string

// The sides, by the names of their files.
const (
	Me     Side = "me"     // the microphone
	Others Side = "others" // the sound of a call
)

var sides = []Side{Me, Others}

func (s Side) file() string { return string(s) + ".wav" }

// soundFolder is in the folder of a note while it has sound. A file for each side can be
// played with any program, and tapeFile is what Wallfacer has to know about them.
const (
	soundFolder = "sound"
	tapeFile    = "sound.json"
)

// A tape is what was recorded one time after the other. The files of both sides begin at
// the same time, and a side that has less is silent for the rest. Places are in samples
// from the beginning of the files.
type tape struct {
	Before    int64   `json:"before,omitzero"`     // samples of earlier sound that is deleted
	Recording string  `json:"recording,omitempty"` // the one that goes on
	Takes     []take  `json:"takes"`
	Pieces    []heard `json:"pieces,omitempty"` // what a listener was given, see [Folder.Hear]
}

// A take is one recording.
type take struct {
	speech.Span

	Call  bool `json:"call,omitzero"`  // the others are recorded apart
	Heard bool `json:"heard,omitzero"` // it is in the transcript
}

func (t take) empty() bool { return t.To <= t.From }

func (f Folder) soundPath(id, file string) string { return filepath.Join(f.dir, id, soundFolder, file) }

func (f Folder) removeSound(id string) error {
	if err := os.RemoveAll(f.soundPath(id, "")); err != nil {
		return fmt.Errorf("delete the sound of the note %s: %w", id, err)
	}
	return nil
}

// readTape returns the tape of a note. A new one goes on where the sound ended that is
// deleted, so that the times in the transcript do.
func (f Folder) readTape(n Note) (tape, error) {
	data, err := f.load(n.ID, filepath.Join(soundFolder, tapeFile))
	if err != nil {
		return tape{}, err
	}
	if data == "" {
		return tape{Before: int64(math.Round(n.Sound.Seconds * speech.Rate))}, nil
	}
	var t tape
	if err := json.Unmarshal([]byte(data), &t, jsonopt.Read); err != nil {
		return tape{}, fmt.Errorf("read %s of the note %s: %w", tapeFile, n.ID, err)
	}
	return t, nil
}

func (f Folder) writeTape(id string, t tape) error {
	if err := wholefile.WriteJSON(f.soundPath(id, tapeFile), t, 0o600); err != nil {
		return soundError("write "+tapeFile, id, err)
	}
	return nil
}

// soundError says that the disk is full in a way that a person can be told.
func soundError(what, id string, err error) error {
	if diskfull.Is(err) {
		err = errors.Join(ErrSoundFull, err)
	}
	return fmt.Errorf("%s of the note %s: %w", what, id, err)
}

// recorded returns how many samples the longer side has.
func (f Folder) recorded(id string) int64 {
	var most int64
	for _, s := range sides {
		if info, err := os.Stat(f.soundPath(id, s.file())); err == nil {
			most = max(most, samplesOf(info.Size()))
		}
	}
	return most
}

func samplesOf(size int64) int64 { return max(0, size-speech.HeaderSize) / 2 }

// lastWritten returns when sound was written, or the zero time.
func (f Folder) lastWritten(id string) time.Time {
	var last time.Time
	for _, s := range sides {
		if info, err := os.Stat(f.soundPath(id, s.file())); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last
}

// writeSound puts samples into the file of a side. What is skipped is silent.
func (f Folder) writeSound(id string, side Side, at int64, samples []byte) (err error) {
	file, err := os.OpenFile(f.soundPath(id, side.file()), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return soundError("open the sound", id, err)
	}
	defer func() {
		if e := file.Close(); e != nil && err == nil {
			err = soundError("write the sound", id, e)
		}
	}()
	if _, err := file.WriteAt(samples, speech.HeaderSize+2*at); err != nil {
		return soundError("write the sound", id, err)
	}
	info, err := file.Stat()
	if err != nil {
		return soundError("read the length of the sound", id, err)
	}
	if _, err := file.WriteAt(speech.Header(samplesOf(info.Size())), 0); err != nil {
		return soundError("write the sound", id, err)
	}
	return nil
}

// An openSound is the sound of a note while it is read. The samples of a side that was
// not recorded end at once.
type openSound struct {
	samples [2]*io.SectionReader // by the order of sides
	files   []*os.File
}

func (f Folder) openSound(id string) (*openSound, error) {
	o := &openSound{}
	for i, s := range sides {
		// Windows deletes a file that is being read only when it was opened like this.
		file, err := os.OpenInRoot(f.soundPath(id, ""), s.file())
		if errors.Is(err, os.ErrNotExist) {
			o.samples[i] = io.NewSectionReader(nil, 0, 0)
			continue
		}
		if err != nil {
			o.close()
			return nil, fmt.Errorf("read the sound of the note %s: %w", id, err)
		}
		o.files = append(o.files, file)
		info, err := file.Stat()
		if err != nil {
			o.close()
			return nil, fmt.Errorf("read the sound of the note %s: %w", id, err)
		}
		o.samples[i] = io.NewSectionReader(file, speech.HeaderSize, 2*samplesOf(info.Size()))
	}
	return o, nil
}

func (o *openSound) close() {
	for _, f := range o.files {
		_ = f.Close() // it was only read
	}
}
