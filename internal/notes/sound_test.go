// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

const second = time.Second

// record records the microphone, and the others when there is sound of them.
func record(t *testing.T, f notes.Folder, id string, me, others speech.Wave) notes.Note {
	t.Helper()
	_, recording, err := f.Record(id, others != nil)
	if err != nil {
		t.Fatal(err)
	}
	add(t, f, id, recording, notes.Me, 0, me)
	add(t, f, id, recording, notes.Others, 0, others)
	n, err := f.EndRecording(id, recording)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func add(t *testing.T, f notes.Folder, id, recording string, side notes.Side, at int, w speech.Wave) {
	t.Helper()
	if len(w) == 0 {
		return
	}
	if err := f.AddSound(id, recording, side, int64(at), w.Bytes()); err != nil {
		t.Fatal(err)
	}
}

func readNote(t *testing.T, f notes.Folder, id string) notes.Note {
	t.Helper()
	n, err := f.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// soundOf returns the samples in the file of a side, and checks that it says how many.
func soundOf(t *testing.T, dir, id, file string) speech.Wave {
	t.Helper()
	raw := fileOf(t, dir, id, "sound", file)
	samples := speech.WaveOf([]byte(raw[speech.HeaderSize:]))
	if raw[:speech.HeaderSize] != string(speech.Header(int64(len(samples)))) {
		t.Errorf("%s does not say how long it is", file)
	}
	return samples
}

func wantNoSound(t *testing.T, dir, id string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, id, "sound")); !os.IsNotExist(err) {
		t.Errorf("the sound is still there: %v", err)
	}
}

// TestRecord checks that sound is written as it comes: twice, in the wrong order, and with
// a gap, which is silent.
func TestRecord(t *testing.T) {
	f, dir, n := newNote(t, notes.New{Title: "Planning"})
	n, recording, err := f.Record(n.ID, true)
	if err != nil || n.Sound.State != notes.Recording || !n.Sound.Busy() || n.Sound.Since.IsZero() {
		t.Fatalf("got %+v, %v", n.Sound, err)
	}
	a, b, c := speechtest.Tone(300, second), speechtest.Tone(400, second), speechtest.Tone(500, second)
	add(t, f, n.ID, recording, notes.Me, 0, a)
	add(t, f, n.ID, recording, notes.Me, 3*speech.Rate, c)
	add(t, f, n.ID, recording, notes.Me, speech.Rate, b)
	add(t, f, n.ID, recording, notes.Me, speech.Rate, b)
	add(t, f, n.ID, recording, notes.Others, speech.Rate, c)
	if got, want := soundOf(t, dir, n.ID, "me.wav"), speechtest.Join(a, b, speechtest.Quiet(second), c); !slices.Equal(got, want) {
		t.Errorf("me.wav has %s of other sound", got.Length())
	}
	if got, want := soundOf(t, dir, n.ID, "others.wav"), speechtest.Join(speechtest.Quiet(second), c); !slices.Equal(got, want) {
		t.Errorf("others.wav has %s of other sound", got.Length())
	}
	n, err = f.EndRecording(n.ID, recording)
	if err != nil || n.Sound.State != notes.Waiting || n.Sound.Seconds != 4 || n.Sound.Heard != 0 {
		t.Errorf("after the end: %+v, %v", n.Sound, err)
	}
	if got := readNote(t, f, n.ID); got.Sound.State != n.Sound.State || got.Sound.Seconds != 4 || !got.Sound.Since.Equal(n.Sound.Since) {
		t.Errorf("the note has %+v, want %+v", got.Sound, n.Sound)
	}
	if got := soundOf(t, dir, n.ID, "me.wav"); got.Length() != 4*second {
		t.Errorf("me.wav is %s long", got.Length())
	}
}

// TestRecord_Refused checks that sound gets only into the recording that goes on, and into
// a place that it can have.
func TestRecord_Refused(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	some := speechtest.Tone(300, second).Bytes()
	if _, _, err := f.Record("not-there", false); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("a note that is not there: %v", err)
	}
	if err := f.AddSound(n.ID, "", notes.Me, 0, some); !errors.Is(err, notes.ErrNotRecording) {
		t.Errorf("before the beginning: %v", err)
	}
	if _, err := f.EndRecording(n.ID, ""); !errors.Is(err, notes.ErrNotRecording) {
		t.Errorf("an end before the beginning: %v", err)
	}
	_, recording, err := f.Record(n.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Record(n.ID, false); !errors.Is(err, notes.ErrRecording) {
		t.Errorf("a second one: %v", err)
	}
	if _, err := f.DeleteSound(n.ID); !errors.Is(err, notes.ErrRecording) {
		t.Errorf("a deletion: %v", err)
	}
	if _, err := f.HearAgain(n.ID); !errors.Is(err, notes.ErrRecording) {
		t.Errorf("written down meanwhile: %v", err)
	}
	const eightHours = 8 * 60 * 60 * speech.Rate
	for name, c := range map[string]struct {
		recording string
		side      notes.Side
		at        int64
		samples   []byte
		want      error
	}{
		"another recording":   {"another", notes.Me, 0, some, notes.ErrNotRecording},
		"no recording":        {"", notes.Me, 0, some, notes.ErrNotRecording},
		"another side":        {recording, "../../me", 0, some, notes.ErrSoundPlace},
		"before the start":    {recording, notes.Me, -1, some, notes.ErrSoundPlace},
		"half a sample":       {recording, notes.Me, 0, some[:3], notes.ErrSoundPlace},
		"after eight hours":   {recording, notes.Me, eightHours, some, notes.ErrSoundLong},
		"over eight hours":    {recording, notes.Me, eightHours - 1, some, notes.ErrSoundLong},
		"a place without end": {recording, notes.Me, 1<<63 - 1, some, notes.ErrSoundLong},
	} {
		if err := f.AddSound(n.ID, c.recording, c.side, c.at, c.samples); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if _, err := f.EndRecording(n.ID, "another"); !errors.Is(err, notes.ErrNotRecording) {
		t.Errorf("the end of another one: %v", err)
	}

	// Nothing was recorded, so the note is as it was.
	n, err = f.EndRecording(n.ID, "")
	if err != nil || n.Sound.Busy() || n.Sound.State != notes.NoSound {
		t.Errorf("got %+v, %v", n.Sound, err)
	}
	wantNoSound(t, dir, n.ID)
	if err := f.AddSound(n.ID, recording, notes.Me, 0, some); !errors.Is(err, notes.ErrNotRecording) {
		t.Errorf("after the end: %v", err)
	}

	writeFile(t, "{", dir, n.ID, "note.json")
	if _, _, err := f.Record(n.ID, false); !errors.Is(err, notes.ErrRecord) {
		t.Errorf("a note.json with a mistake: %v", err)
	}
	wantNoSound(t, dir, n.ID)
}

func TestRecord_FullDisk(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has a file that is always full")
	}
	f, dir, n := newNote(t, notes.New{})
	_, recording, err := f.Record(n.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/full", filepath.Join(dir, n.ID, "sound", "me.wav")); err != nil {
		t.Fatal(err)
	}
	if err := f.AddSound(n.ID, recording, notes.Me, 0, []byte{1, 2}); !errors.Is(err, notes.ErrSoundFull) {
		t.Errorf("got %v", err)
	}
}

// TestFollow checks that a recording ends with what is there when nothing comes any more,
// also after the server was started again, and not while something comes.
func TestFollow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, dir, n := newNote(t, notes.New{})
		_, recording, err := f.Record(n.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		stopped, stop := context.WithCancel(t.Context())
		stop()
		if ended, err := f.Follow(stopped, n.ID); ended || !errors.Is(err, context.Canceled) {
			t.Errorf("when the server stops: %v, %v", ended, err)
		}
		start := time.Now()
		done := make(chan bool)
		go func() {
			ended, err := f.Follow(t.Context(), n.ID)
			if err != nil {
				t.Error(err)
			}
			done <- ended
		}()
		for i := range 5 {
			time.Sleep(90 * second)
			add(t, f, n.ID, recording, notes.Me, i*speech.Rate, speechtest.Tone(300, second))
			// The clock of the disk is not the one of this test.
			if err := os.Chtimes(filepath.Join(dir, n.ID, "sound", "me.wav"), time.Time{}, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if ended := <-done; !ended {
			t.Error("it has not ended the recording")
		}
		if took := time.Since(start); took < 450*second+2*time.Minute || took > 450*second+2*time.Minute+5*second {
			t.Errorf("it ended after %s", took)
		}
		if n := readNote(t, f, n.ID); n.Sound.State != notes.Waiting || n.Sound.Seconds != 5 {
			t.Errorf("the note has %+v", n.Sound)
		}
	})
}

// TestFollow_EndedByOthers checks that it does not say that it ended what somebody else
// ended or deleted.
func TestFollow_EndedByOthers(t *testing.T) {
	for name, end := range map[string]func(notes.Folder, string) error{
		"ended":   func(f notes.Folder, id string) error { _, err := f.EndRecording(id, ""); return err },
		"deleted": func(f notes.Folder, id string) error { return f.Delete(id) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, _, n := newNote(t, notes.New{})
				if _, _, err := f.Record(n.ID, false); err != nil {
					t.Fatal(err)
				}
				time.AfterFunc(10*second, func() {
					if err := end(f, n.ID); err != nil {
						t.Error(err)
					}
				})
				start := time.Now()
				if ended, err := f.Follow(t.Context(), n.ID); ended || err != nil || time.Since(start) > 12*second {
					t.Errorf("got %v, %v after %s", ended, err, time.Since(start))
				}
			})
		})
	}
}

// TestPlay checks that the sound can be heard as one file, from any place in it.
func TestPlay(t *testing.T) {
	f, _, n := newNote(t, notes.New{})
	if _, err := f.Play(n.ID); !errors.Is(err, notes.ErrNoSound) {
		t.Errorf("a note without sound: %v", err)
	}
	record(t, f, n.ID, speech.Wave{1, 2, 3, 30000, -30000}, speech.Wave{10, 20, 30, 10000, -10000, 7, 8})
	p, err := f.Play(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	want := append(speech.Header(7), speech.Wave{11, 22, 33, 32767, -32768, 7, 8}.Bytes()...)
	if got, err := io.ReadAll(p); err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	if p.At.IsZero() {
		t.Error("it does not say from when it is")
	}
	for from := range want {
		for to := from; to <= len(want)+1; to++ {
			got := make([]byte, to-from)
			k, err := p.ReadAt(got, int64(from))
			if end := min(to, len(want)); !slices.Equal(got[:k], want[from:end]) || (to > end) != errors.Is(err, io.EOF) {
				t.Fatalf("from %d to %d: %v, %v", from, to, got[:k], err)
			}
		}
	}
}

// TestForEvent_Recorded checks that a note stays with the event at which it was recorded,
// also while nothing of that is in a transcript.
func TestForEvent_Recorded(t *testing.T) {
	f := notes.In(t.TempDir())
	event := calendar.Event{Calendar: "work", UID: "1", Title: "Planning", Start: monday}
	n, err := f.ForEvent(event)
	if err != nil {
		t.Fatal(err)
	}
	moved := event
	moved.Start = monday.Add(5 * time.Hour)
	stays := func(when string) {
		t.Helper()
		if got, err := f.ForEvent(moved); err != nil || got.ID != n.ID || !got.At.Equal(monday) {
			t.Errorf("%s the note is at %v, %v", when, got.At, err)
		}
	}
	_, recording, err := f.Record(n.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	stays("while it is recorded")
	add(t, f, n.ID, recording, notes.Me, 0, turns(second, 300))
	if _, err := f.EndRecording(n.ID, recording); err != nil {
		t.Fatal(err)
	}
	stays("when it was recorded")
	if _, err := f.DeleteSound(n.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.ForEvent(moved); err != nil || !got.At.Equal(moved.Start) {
		t.Errorf("without its sound it is at %v, %v", got.At, err)
	}
}
