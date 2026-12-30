// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

// hear has what waits in a note written down.
func hear(t *testing.T, f notes.Folder, id string, l speech.Listener, keep speech.Keep) notes.Note {
	t.Helper()
	if _, err := f.Hear(t.Context(), id, l, speech.Hint{}, keep); err != nil {
		t.Fatal(err)
	}
	return readNote(t, f, id)
}

func again(t *testing.T, f notes.Folder, id string) {
	t.Helper()
	if n, err := f.HearAgain(id); err != nil || n.Sound.State != notes.Waiting {
		t.Fatalf("got %+v, %v", n.Sound, err)
	}
}

// turns is sound in which three voices speak one after the other, with this much silence
// behind each.
func turns(pause time.Duration, tones ...float64) speech.Wave {
	var w speech.Wave
	for _, hz := range tones {
		w = append(w, speechtest.Join(speechtest.Tone(hz, 2*second), speechtest.Quiet(pause))...)
	}
	return w
}

// TestHear checks that the transcript has what both sides said in the order of time, with
// their names, and that the sound is gone then.
func TestHear(t *testing.T) {
	f, dir, n := newNote(t, notes.New{Title: "Planning", People: []string{"Anna", "Ben Ott"}, Event: &calendar.Event{
		People: []calendar.Person{{Name: "Anna"}, {Name: "Ben Ott", Me: true}},
	}})
	me := speechtest.Join(speechtest.Tone(300, 2*second), speechtest.Quiet(40*second), speechtest.Tone(500, 2*second))
	others := speechtest.Join(speechtest.Quiet(20*second), speechtest.Tone(400, 3*second))
	record(t, f, n.ID, me, others)
	ear := &speechtest.Ear{}
	n = hear(t, f, n.ID, ear, speech.KeepNot)
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:00] **Ben Ott:** Tone 300.\n\n[0:00:20] **Others:** Tone 400.\n\n[0:00:42] **Ben Ott:** Tone 500.\n"; got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	if s := n.Sound; s.State != notes.NoSound || s.Busy() || s.Seconds != 44 || s.Heard != 44 || s.Problem != "" {
		t.Errorf("the sound is %+v", s)
	}
	if !n.Transcript || !slices.Equal(n.People, []string{"Anna", "Ben Ott"}) {
		t.Errorf("the people are %v", n.People)
	}
	wantNoSound(t, dir, n.ID)
	if got, want := ear.Hints()[0].Words, []string{"Planning", "Anna", "Ben Ott"}; !slices.Equal(got, want) {
		t.Errorf("the listener was told of %v, want %v", got, want)
	}

	// The times go on where the sound ended that is deleted.
	record(t, f, n.ID, speechtest.Tone(600, 2*second), nil)
	n = hear(t, f, n.ID, ear, speech.KeepNot)
	if got := fileOf(t, dir, n.ID, "transcript.md"); !strings.HasSuffix(got, "Tone 500.\n\n[0:00:44] Tone 600.\n") {
		t.Errorf("the transcript is %q", got)
	}
	if n.Sound.Seconds != 46 || n.Sound.Heard != 46 {
		t.Errorf("the sound is %+v", n.Sound)
	}
}

// TestHear_Names checks who speaks when nobody says who the person is, and that a
// microphone alone names nobody, as everybody in a room is in front of it.
func TestHear_Names(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(0, 300), speechtest.Quiet(second))
	record(t, f, n.ID, turns(0, 400), nil)
	n = hear(t, f, n.ID, &speechtest.Ear{Untimed: true}, speech.KeepNot)
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:00] **Me:** Tone 300.\n\n[0:00:02] Tone 400.\n"; got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	if len(n.People) > 0 {
		t.Errorf("the people are %v", n.People)
	}
}

// TestHear_Paragraphs checks that what somebody says is one paragraph until there is a
// pause or half a minute is over, and that a mark for something missing stands alone.
func TestHear_Paragraphs(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, speechtest.Join(turns(second, 300, 400), turns(4*second, 300, 400, 500, 600, 700, 800)), nil)
	hear(t, f, n.ID, &speechtest.Ear{}, speech.KeepNot)
	want := "[0:00:00] Tone 300. Tone 400. Tone 300. Tone 400. Tone 500. Tone 600.\n\n[0:00:30] Tone 700. Tone 800.\n"
	if got := fileOf(t, dir, n.ID, "transcript.md"); got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}

	f, dir, n = newNote(t, notes.New{})
	hum := speechtest.Tone(100, 2*second) // a voice for the cut, and nothing for the listener
	for i := range hum {
		hum[i] /= 4
	}
	record(t, f, n.ID, turns(3*second, 300, 400), speechtest.Join(speechtest.Quiet(2*second), hum))
	hear(t, f, n.ID, &speechtest.Ear{Untimed: true, Before: func(asked int) error {
		if asked == 1 {
			return speechtest.Problem(speech.Unfit)
		}
		return nil
	}}, speech.KeepNot)
	want = "[0:00:00] **Me:** (What was said here until 0:00:02 could not be written down.)\n\n[0:00:04] **Me:** Tone 400.\n"
	if got := fileOf(t, dir, n.ID, "transcript.md"); got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
}

// TestHear_WrittenUp checks that a note is to be written up once more when more was recorded.
func TestHear_WrittenUp(t *testing.T) {
	f, _, n := newNote(t, notes.New{Text: "We ship on Friday."})
	if _, err := f.Begin(n.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteUp(t.Context(), n.ID, func(context.Context, string) (string, error) {
		return `{"title": "Ship", "summary": ["We ship on Friday."]}`, nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	record(t, f, n.ID, turns(0, 300), nil)
	if n = hear(t, f, n.ID, &speechtest.Ear{}, speech.KeepNot); n.WriteUp.State != notes.Planned {
		t.Errorf("the write-up is %q", n.WriteUp.State)
	}
	if _, err := f.Begin(n.ID); err != nil {
		t.Errorf("it cannot begin: %v", err)
	}
}

// TestHear_Kept checks how long the sound stays when the person keeps it.
func TestHear_Kept(t *testing.T) {
	for keep, days := range map[speech.Keep]int{speech.KeepWeek: 7, speech.KeepMonth: 30, speech.KeepNote: 0} {
		t.Run(string(keep), func(t *testing.T) {
			f, dir, n := newNote(t, notes.New{})
			record(t, f, n.ID, turns(0, 300), nil)
			n = hear(t, f, n.ID, &speechtest.Ear{}, keep)
			if n.Sound.State != notes.SoundKept || n.Sound.Heard != 2 || (n.Sound.Until == nil) != (days == 0) {
				t.Fatalf("the sound is %+v", n.Sound)
			}
			if _, err := f.HearAgain(n.ID); !errors.Is(err, notes.ErrHeard) {
				t.Errorf("once more: %v", err)
			}
			end := time.Now().AddDate(0, 0, days)
			if days == 0 {
				end = end.AddDate(9, 0, 0)
			}
			if err := f.DeleteDue(end.Add(-time.Minute)); err != nil {
				t.Fatal(err)
			}
			if got := soundOf(t, dir, n.ID, "me.wav"); got.Length() != 2*second {
				t.Errorf("%s of sound is there", got.Length())
			}
			if days == 0 {
				return
			}
			if err := f.DeleteDue(end.Add(time.Minute)); err != nil {
				t.Fatal(err)
			}
			wantNoSound(t, dir, n.ID)
			if n := readNote(t, f, n.ID); n.Sound.State != notes.NoSound || n.Sound.Until != nil {
				t.Errorf("the sound is %+v", n.Sound)
			}
		})
	}
}

// TestHear_MissingPart checks that the transcript says where something is missing, that
// the sound stays then, and that it gets into its place with another try.
func TestHear_MissingPart(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(10*second, 300, 400, 500), speechtest.Quiet(second))
	ear := &speechtest.Ear{Untimed: true, Before: func(asked int) error {
		if asked == 2 {
			return speechtest.Problem(speech.Unfit)
		}
		return nil
	}}
	n = hear(t, f, n.ID, ear, speech.KeepNot)
	const mark = "[0:00:11] **Me:** (What was said here until 0:00:14 could not be written down.)"
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:00] **Me:** Tone 300.\n\n"+mark+"\n\n[0:00:23] **Me:** Tone 500.\n"; got != want {
		t.Fatalf("the transcript is %q, want %q", got, want)
	}
	if s := n.Sound; s.State != notes.SoundKept || s.Missing != 1 || s.Problem != speech.Unfit || s.Until != nil || s.Heard != 36 {
		t.Errorf("the sound is %+v", s)
	}
	if err := f.DeleteDue(time.Now().AddDate(9, 0, 0)); err != nil {
		t.Fatal(err)
	}

	again(t, f, n.ID)
	n = hear(t, f, n.ID, ear, speech.KeepNot)
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:00] **Me:** Tone 300.\n\n[0:00:11] **Me:** Tone 400.\n\n[0:00:23] **Me:** Tone 500.\n"; got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	if asked := len(ear.Hints()); asked != 4 {
		t.Errorf("the listener was asked %d times for 3 parts and one more try", asked)
	}
	if n.Sound.State != notes.NoSound || n.Sound.Missing != 0 {
		t.Errorf("the sound is %+v", n.Sound)
	}
	wantNoSound(t, dir, n.ID)
}

// TestHear_MissingPartEdited checks that what was missing is not lost when somebody took
// the mark out of the transcript.
func TestHear_MissingPartEdited(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(10*second, 300, 400), nil)
	fails := true
	ear := &speechtest.Ear{Untimed: true, Before: func(asked int) error {
		if fails && asked > 1 {
			return speechtest.Problem(speech.Unfit)
		}
		return nil
	}}
	hear(t, f, n.ID, ear, speech.KeepWeek)
	writeFile(t, "What I heard myself.\n", dir, n.ID, "transcript.md")
	again(t, f, n.ID)
	if n = hear(t, f, n.ID, ear, speech.KeepWeek); n.Sound.Missing != 1 || n.Sound.State != notes.SoundKept {
		t.Errorf("after another failure the sound is %+v", n.Sound)
	}
	fails = false
	again(t, f, n.ID)
	n = hear(t, f, n.ID, ear, speech.KeepWeek)
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "What I heard myself.\n\n[0:00:11] Tone 400.\n"; got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	if n.Sound.Missing != 0 || n.Sound.Until == nil {
		t.Errorf("the sound is %+v", n.Sound)
	}
}

// TestHear_Fails checks that nothing gets into the transcript when nothing can be written
// down, that the sound stays, and that only what is missing is asked for again.
func TestHear_Fails(t *testing.T) {
	for name, c := range map[string]struct {
		problem speech.Problem
		from    int // the first time that it fails
		asked   int
	}{
		"nothing works":             {speech.Unfit, 1, 3},
		"it stops working":          {speech.TookLong, 3, 5},
		"a key that is not right":   {speech.Refused, 1, 1},
		"a key that ends meanwhile": {speech.Refused, 4, 4},
	} {
		t.Run(name, func(t *testing.T) {
			f, dir, n := newNote(t, notes.New{})
			record(t, f, n.ID, turns(10*second, 300, 400, 500, 600, 700, 800), nil)
			fails := true
			ear := &speechtest.Ear{Untimed: true, Before: func(asked int) error {
				if fails && asked >= c.from {
					return speechtest.Problem(c.problem)
				}
				return nil
			}}
			if _, err := f.Hear(t.Context(), n.ID, ear, speech.Hint{}, speech.KeepNot); speech.ProblemOf(err) != c.problem {
				t.Errorf("got %v", err)
			}
			n = readNote(t, f, n.ID)
			if s := n.Sound; s.State != notes.SoundFailed || s.Problem != c.problem || s.Heard != 0 || n.Transcript {
				t.Errorf("the sound is %+v, and there is a transcript: %v", s, n.Transcript)
			}
			if asked := len(ear.Hints()); asked != c.asked {
				t.Errorf("the listener was asked %d times, want %d", asked, c.asked)
			}
			fails = false
			again(t, f, n.ID)
			hear(t, f, n.ID, ear, speech.KeepNot)
			if lines, err := f.Lines(n.ID); err != nil || len(lines) != 6 || lines[5].Text != "Tone 800." {
				t.Errorf("the transcript is %v, %v", lines, err)
			}
			if asked, want := len(ear.Hints()), c.asked+6-(c.from-1); asked != want {
				t.Errorf("the listener was asked %d times, want %d", asked, want)
			}
			wantNoSound(t, dir, n.ID)
		})
	}
}

// TestHear_Stopped checks that a server that stops is no failure, and that the next one
// goes on where it was. A service that is away for a moment is none either.
func TestHear_Stopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, dir, n := newNote(t, notes.New{})
		record(t, f, n.ID, turns(10*second, 300, 400, 500), nil)
		ctx, stop := context.WithCancel(t.Context())
		ear := &speechtest.Ear{Untimed: true, Before: func(asked int) error {
			if asked == 3 {
				stop()
			}
			if asked == 4 {
				return speechtest.Problem(speech.Unreachable)
			}
			return nil
		}}
		if _, err := f.Hear(ctx, n.ID, ear, speech.Hint{}, speech.KeepNot); !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
		n = readNote(t, f, n.ID)
		if s := n.Sound; s.State != notes.Listening || !s.Busy() || s.Done < 0.6 || s.Done > 0.7 || n.Transcript {
			t.Errorf("the sound is %+v", s)
		}
		if _, waiting, err := notes.In(dir).Unfinished(); err != nil || !slices.Equal(waiting, []string{n.ID}) {
			t.Errorf("unfinished are %v, %v", waiting, err)
		}
		hear(t, f, n.ID, ear, speech.KeepNot)
		if lines, _ := f.Lines(n.ID); len(lines) != 3 || len(ear.Hints()) != 5 {
			t.Errorf("the transcript is %v after %d times", lines, len(ear.Hints()))
		}
	})
}

// TestHear_RecordedMore checks that somebody can record while the sound from before is
// written down, that nothing is written down twice then, and nothing lost.
func TestHear_RecordedMore(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(10*second, 300, 400), nil)
	recording := ""
	ear := &speechtest.Ear{Untimed: true, Before: func(asked int) (err error) {
		if asked == 2 {
			_, recording, err = f.Record(n.ID, false)
		}
		return err
	}}
	if n = hear(t, f, n.ID, ear, speech.KeepNot); n.Sound.State != notes.Recording || n.Transcript {
		t.Fatalf("the sound is %+v", n.Sound)
	}
	if goesOn, _, err := f.Unfinished(); err != nil || !slices.Equal(goesOn, []string{n.ID}) {
		t.Errorf("unfinished are %v, %v", goesOn, err)
	}
	add(t, f, n.ID, recording, notes.Me, 0, turns(0, 500))
	if _, err := f.EndRecording(n.ID, recording); err != nil {
		t.Fatal(err)
	}
	hear(t, f, n.ID, ear, speech.KeepNot)
	if got, want := fileOf(t, dir, n.ID, "transcript.md"), "[0:00:00] Tone 300.\n\n[0:00:11] Tone 400.\n\n[0:00:24] Tone 500.\n"; got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	if asked := len(ear.Hints()); asked != 3 {
		t.Errorf("the listener was asked %d times for 3 parts", asked)
	}
}

// TestHear_NothingMore checks that a recording without sound changes nothing about the
// one before it.
func TestHear_NothingMore(t *testing.T) {
	f, _, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(0, 300), nil)
	until := hear(t, f, n.ID, &speechtest.Ear{}, speech.KeepWeek).Sound.Until
	n = record(t, f, n.ID, nil, nil)
	if n.Sound.State != notes.SoundKept || n.Sound.Until == nil || !n.Sound.Until.Equal(*until) || n.Sound.Seconds != 2 {
		t.Errorf("the sound is %+v", n.Sound)
	}
}

// TestHear_Deleted checks that nothing comes back when the sound or the note is deleted
// while it is written down.
func TestHear_Deleted(t *testing.T) {
	for name, remove := range map[string]func(notes.Folder, string) error{
		"the sound": func(f notes.Folder, id string) error { _, err := f.DeleteSound(id); return err },
		"the note":  func(f notes.Folder, id string) error { return f.Delete(id) },
	} {
		t.Run(name, func(t *testing.T) {
			f, dir, n := newNote(t, notes.New{})
			record(t, f, n.ID, turns(10*second, 300, 400), nil)
			ear := &speechtest.Ear{Untimed: true, Before: func(int) error { return remove(f, n.ID) }}
			if _, err := f.Hear(t.Context(), n.ID, ear, speech.Hint{}, speech.KeepNot); err != nil {
				t.Errorf("got %v", err)
			}
			if asked := len(ear.Hints()); asked != 1 {
				t.Errorf("the listener was asked %d times", asked)
			}
			wantNoSound(t, dir, n.ID)
			got, err := f.Read(n.ID)
			if name == "the note" {
				if _, stat := os.Stat(dir + "/" + n.ID); !errors.Is(err, notes.ErrNotFound) || !os.IsNotExist(stat) {
					t.Errorf("the note is back: %v, %v", err, stat)
				}
				return
			}
			if got.Sound.State != notes.NoSound || got.Sound.Seconds != 0 || got.Transcript || got.WriteUp.State != notes.NotWritten {
				t.Errorf("the note has %+v and %+v, %v", got.Sound, got.WriteUp, err)
			}
			if _, err := f.DeleteSound(n.ID); !errors.Is(err, notes.ErrNoSound) {
				t.Errorf("once more: %v", err)
			}
			if _, err := f.HearAgain(n.ID); !errors.Is(err, notes.ErrNoSound) {
				t.Errorf("written down again: %v", err)
			}
		})
	}
}

// TestHear_Silent checks that a recording of nothing is not deleted as if it was written
// down.
func TestHear_Silent(t *testing.T) {
	f, dir, n := newNote(t, notes.New{})
	record(t, f, n.ID, speechtest.Quiet(10*second), nil)
	ear := &speechtest.Ear{}
	if _, err := f.Hear(t.Context(), n.ID, ear, speech.Hint{}, speech.KeepNot); speech.ProblemOf(err) != speech.Silent {
		t.Errorf("got %v", err)
	}
	if n = readNote(t, f, n.ID); n.Sound.State != notes.SoundFailed || n.Sound.Problem != speech.Silent || n.Transcript || len(ear.Hints()) > 0 {
		t.Errorf("the sound is %+v", n.Sound)
	}
	if got := soundOf(t, dir, n.ID, "me.wav"); got.Length() != 10*second {
		t.Errorf("%s of sound is there", got.Length())
	}
}

// TestHear_SaysWhatWasPlanned checks that whoever has a sound written down learns whether a
// write-up waited for it, as it does after each recording, and that nobody else does. Whoever
// plans one after that learns whether they were told.
func TestHear_SaysWhatWasPlanned(t *testing.T) {
	refuses := &speechtest.Ear{Before: func(int) error { return &speech.Error{Problem: speech.Refused, Err: errors.New("no")} }}
	for how, hear := range map[string]func(notes.Folder, string) (notes.Note, error){
		"heard": func(f notes.Folder, id string) (notes.Note, error) {
			return f.Hear(t.Context(), id, &speechtest.Ear{}, speech.Hint{}, speech.KeepNot)
		},
		"failed": func(f notes.Folder, id string) (notes.Note, error) {
			n, err := f.Hear(t.Context(), id, refuses, speech.Hint{}, speech.KeepNot)
			if err == nil && n.ID != "" {
				err = errors.New("it did not fail")
			} else if speech.ProblemOf(err) == speech.Refused {
				err = nil
			}
			return n, err
		},
		"nobody": func(f notes.Folder, id string) (notes.Note, error) { return f.NotHeard(id, speech.Nobody) },
	} {
		for _, planned := range []bool{true, false} {
			f, _, n := newNote(t, notes.New{})
			record(t, f, n.ID, turns(0, 300), nil)
			if !planned {
				if err := f.Unplan(n.ID); err != nil {
					t.Fatal(err)
				}
			}
			n, err := hear(f, n.ID)
			if err != nil || n.Sound.Busy() || (n.WriteUp.State == notes.Planned) != planned {
				t.Errorf("%s, planned %v: the write-up is %+v and the sound %+v, %v", how, planned, n.WriteUp, n.Sound, err)
			}
			if _, already, err := f.Plan(n.ID); err != nil || already != planned {
				t.Errorf("%s, planned %v: whoever plans it next learns %v, %v", how, planned, already, err)
			}
			if again, err := hear(f, n.ID); err != nil || again.ID != "" {
				t.Errorf("%s, once more: got %+v, %v", how, again, err)
			}
		}
	}
}

// TestNotHeard checks that a sound is kept without a fault when nobody is chosen, and that
// it can be written down later.
func TestNotHeard(t *testing.T) {
	f, _, n := newNote(t, notes.New{})
	record(t, f, n.ID, turns(0, 300), nil)
	for problem, want := range map[speech.Problem]notes.SoundState{speech.Nobody: notes.SoundKept, speech.NoModel: notes.SoundFailed} {
		if _, err := f.NotHeard(n.ID, problem); err != nil {
			t.Fatal(err)
		}
		if n := readNote(t, f, n.ID); n.Sound.State != want || n.Sound.Problem != problem || n.Sound.Until != nil {
			t.Errorf("%s: the sound is %+v", problem, n.Sound)
		}
		again(t, f, n.ID)
	}
	if n = hear(t, f, n.ID, &speechtest.Ear{}, speech.KeepNot); !n.Transcript {
		t.Errorf("the note has %+v", n)
	}
	if _, err := f.NotHeard(n.ID, speech.NoModel); err != nil || readNote(t, f, n.ID).Sound.State != notes.NoSound {
		t.Errorf("without sound: %v", err)
	}
	if _, err := f.NotHeard("not-there", speech.NoModel); err != nil {
		t.Errorf("a note that is not there: %v", err)
	}
}
