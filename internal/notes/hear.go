// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/speech"
)

// heard is a part of a take that a listener was given.
type heard struct {
	speech.Piece

	Take  int    `json:"take"`
	Done  bool   `json:"done,omitzero"`
	Lines []said `json:"lines,omitempty"`
	// Marked is a piece in whose place the transcript says that it is missing.
	Marked bool `json:"marked,omitzero"`
}

// said is a line that a listener wrote, with its time in the files.
type said struct {
	At   float64 `json:"at"` // seconds
	Text string  `json:"text"`
}

// errOvertaken means that somebody recorded more or deleted the sound while it was
// written down.
var errOvertaken = errors.New("the sound is not the same any more")

// manyInARow is how many pieces fail before the others are not tried any more: a service
// that is away would take a minute for each.
const manyInARow = 3

// HearAgain has the sound of a note wait to be written down once more, as far as it is
// not in the transcript, and the note to be written up from it. [Folder.Hear] has to follow.
func (f Folder) HearAgain(id string) (Note, error) {
	return f.change(id, func(n *Note) error {
		switch s := n.Sound; {
		case s.State == NoSound:
			return ErrNoSound
		case s.State == Recording:
			return ErrRecording
		case s.Busy():
			return nil
		case s.Heard >= s.Seconds && s.Missing == 0:
			return ErrHeard
		}
		n.Sound.become(Waiting, "")
		n.WriteUp.followsSound()
		return nil
	})
}

// NotHeard says in a note whose sound waits that nobody can write it down. Without
// anybody chosen, that is no fault, and the sound is kept until there is. The note is
// returned as by [Folder.Hear].
func (f Folder) NotHeard(id string, why speech.Problem) (Note, error) {
	n, err := f.change(id, func(n *Note) error {
		if n.Sound.State != Waiting && n.Sound.State != Listening {
			return errOvertaken
		}
		if why == speech.Nobody {
			n.Sound.become(SoundKept, why)
		} else {
			n.Sound.become(SoundFailed, why)
		}
		return nil
	})
	if errors.Is(err, errOvertaken) || errors.Is(err, ErrNotFound) {
		return Note{}, nil
	}
	return n, err
}

// Hear has a listener write down the sound that waits in a note, and puts it into the
// transcript when all of it is done. Then the sound is deleted when keep says so.
//
// A part that fails is marked in the transcript, and the sound stays. When all fails, the
// note says why, and the error is for the log. What ctx ends goes on with the next call
// where it was, and so does a sound to which more was recorded meanwhile.
//
// The note is returned as it was when nothing more came from the sound, and an empty one
// when this call did not get it that far. So of all who look for [Planned] there, only one
// finds it, and none when [Folder.Plan] came later.
func (f Folder) Hear(ctx context.Context, id string, l speech.Listener, hint speech.Hint, keep speech.Keep) (Note, error) {
	var n Note
	h, err := f.newHearing(id, l, hint)
	if errors.Is(err, errOvertaken) {
		return Note{}, nil
	}
	if err == nil {
		err = h.listen(ctx)
		h.sound.close() // some disks delete no file that is open
	}
	if err == nil {
		n, err = h.finish(keep)
	}
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, errOvertaken), errors.Is(err, ErrNotFound):
		return Note{}, nil
	case ctx.Err() != nil:
		return Note{}, ctx.Err()
	}
	n, saying := f.NotHeard(id, speech.ProblemOf(err))
	return n, errors.Join(err, saying)
}

// A hearing is one time that the sound of a note is written down.
type hearing struct {
	folder Folder
	note   Note
	tape   tape
	sound  *openSound

	listener speech.Listener
	hint     speech.Hint

	failure error // of the last piece that failed
}

// newHearing finds out what there is to write down.
func (f Folder) newHearing(id string, l speech.Listener, hint speech.Hint) (*hearing, error) {
	h := &hearing{folder: f, listener: l, hint: hint}
	n, err := f.change(id, func(n *Note) (err error) {
		if n.Sound.State != Waiting && n.Sound.State != Listening {
			return errOvertaken
		}
		n.Sound.become(Listening, "")
		h.tape, err = f.readTape(*n)
		return err
	})
	if err != nil {
		return nil, err
	}
	h.note = n
	h.hint.Words = append(slices.Clone(hint.Words), slices.DeleteFunc(append([]string{n.Title}, n.People...), func(w string) bool { return w == "" })...)
	if h.sound, err = f.openSound(id); err != nil {
		return nil, err
	}
	if err := h.cut(); err != nil {
		h.sound.close()
		return nil, err
	}
	return h, nil
}

// cut makes pieces of the takes that are not in the transcript. A piece that is done from
// an earlier time is not made again, and one that is missing in the transcript stays.
func (h *hearing) cut() error {
	var pieces []heard
	for i, t := range h.tape.Takes {
		if t.Heard {
			for _, p := range h.tape.Pieces {
				if p.Take == i {
					pieces = append(pieces, p)
				}
			}
			continue
		}
		cut, err := speech.Cut([]speech.Source{{Sound: h.sound.samples[0], Part: t.Span}, {Sound: h.sound.samples[1], Part: t.Span}}, h.listener.Timed())
		if err != nil {
			return err
		}
		for _, p := range cut {
			k := slices.IndexFunc(h.tape.Pieces, func(old heard) bool { return old.Done && old.Take == i && old.Is(p) })
			if k >= 0 {
				pieces = append(pieces, h.tape.Pieces[k])
				continue
			}
			pieces = append(pieces, heard{Piece: p, Take: i})
		}
	}
	h.tape.Pieces = pieces
	return nil
}

// listen has each piece written down.
func (h *hearing) listen(ctx context.Context) error {
	inARow := 0
	for i := range h.tape.Pieces {
		p := &h.tape.Pieces[i]
		if p.Done {
			continue
		}
		lines, err := speech.Hear(ctx, h.listener, h.sound.samples[p.Source], p.Piece, h.hint)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			h.failure = fmt.Errorf("write down %s to %s: %w", clock(p.From()), clock(p.To()), err)
			if inARow++; inARow == manyInARow || speech.ProblemOf(err).Lasts() {
				return h.failure
			}
			continue
		}
		inARow, p.Done = 0, true
		for _, l := range lines {
			p.Lines = append(p.Lines, said{At: l.At.Seconds(), Text: l.Text})
		}
		if err := h.save(i + 1); err != nil {
			return err
		}
	}
	if h.failure != nil && !slices.ContainsFunc(h.tape.Pieces, func(p heard) bool { return p.Done || p.Marked }) {
		return h.failure
	}
	return nil
}

// save keeps what is written down until now, and says how far it is. The pieces are kept
// as well when more is recorded meanwhile.
func (h *hearing) save(done int) error {
	_, err := h.folder.change(h.note.ID, func(n *Note) error {
		if n.Sound.State == NoSound {
			return errOvertaken
		}
		t, err := h.folder.readTape(*n)
		if err != nil {
			return err
		}
		t.Pieces = h.tape.Pieces
		if err := h.folder.writeTape(n.ID, t); err != nil {
			return err
		}
		if n.Sound.State != Listening {
			return errOvertaken
		}
		n.Sound.Done = float64(done) / float64(len(h.tape.Pieces))
		return nil
	})
	return err
}

// errSilent is a recording in which nobody says anything. It is kept: with the wrong
// microphone, or one that was muted, the person has to know.
var errSilent = &speech.Error{Problem: speech.Silent, Err: errors.New("nobody says anything in the recording")}

// finish puts what was said into the transcript, and marks there what is missing.
func (h *hearing) finish(keep speech.Keep) (Note, error) {
	n, err := h.folder.change(h.note.ID, func(n *Note) error {
		if n.Sound.State != Listening {
			return errOvertaken
		}
		if err := h.write(n); err != nil {
			return err
		}
		if err := h.folder.writeTape(n.ID, h.tape); err != nil {
			return err
		}
		n.Sound.become(SoundKept, "")
		n.Sound.Heard, n.Sound.Missing = n.Sound.Seconds, 0
		for _, p := range h.tape.Pieces {
			if p.Marked {
				n.Sound.Missing++
				n.Sound.Problem = speech.ProblemOf(h.failure)
			}
		}
		if n.Sound.Missing == 0 {
			n.Sound.Until = keep.Until(time.Now())
		}
		return nil
	})
	if err != nil || n.Sound.Until == nil || n.Sound.Until.After(time.Now()) {
		return n, err
	}
	without, err := h.folder.DeleteSound(n.ID)
	n.Sound = without.Sound
	return n, err
}

// write changes the transcript: what was missing gets into its place, and the takes that
// are not in it behind the others.
func (h *hearing) write(n *Note) error {
	content, err := h.folder.load(n.ID, transcriptFile)
	if err != nil {
		return err
	}
	var lines []Line
	silent := true
	for i := range h.tape.Pieces {
		p := &h.tape.Pieces[i]
		said := h.lines(*p)
		switch {
		case !h.tape.Takes[p.Take].Heard:
			lines = append(lines, said...)
			p.Marked = !p.Done
			silent = silent && len(said) == 0
		case p.Marked && p.Done:
			p.Marked = false
			mark := written([]Line{h.mark(*p)})
			if !strings.Contains(content, mark) { // somebody has edited it
				lines = append(lines, said...)
				continue
			}
			content = strings.Replace(content, mark, written(paragraphs(said)), 1)
		}
	}
	for i := range h.tape.Takes {
		t := &h.tape.Takes[i]
		if !t.Heard && silent {
			return errSilent
		}
		t.Heard = true
	}
	slices.SortStableFunc(lines, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	n.WriteUp.wantsMore()
	content = strings.TrimSpace(strings.TrimSpace(content) + "\n\n" + written(paragraphs(lines)))
	return h.folder.write(n.ID, transcriptFile, content+"\n")
}

// lines are what was said in a piece, or the mark when that is not known.
func (h *hearing) lines(p heard) []Line {
	if !p.Done {
		return []Line{h.mark(p)}
	}
	lines := make([]Line, len(p.Lines))
	for i, l := range p.Lines {
		lines[i] = Line{At: h.at(time.Duration(l.At * float64(time.Second))), Speaker: h.speaker(p), Text: l.Text}
	}
	return lines
}

// mark says in the transcript that a piece is missing.
func (h *hearing) mark(p heard) Line {
	text := fmt.Sprintf("(What was said here until %s could not be written down.)", clock(h.at(p.To())))
	return Line{At: h.at(p.From()), Speaker: h.speaker(p), Text: text}
}

// at returns the time in the transcript for one in the files.
func (h *hearing) at(in time.Duration) time.Duration {
	return speech.LengthOf(h.tape.Before) + in
}

// speaker returns who speaks in a piece. The person has their name when the event of the
// note says who they are. A microphone alone can have everybody in the room, so then it
// is not known.
func (h *hearing) speaker(p heard) string {
	switch {
	case !h.tape.Takes[p.Take].Call:
		return ""
	case sides[p.Source] == Others:
		return "Others"
	}
	if h.note.Event != nil {
		if k := slices.IndexFunc(h.note.Event.People, func(p calendar.Person) bool { return p.Me }); k >= 0 {
			return cmp.Or(h.note.Event.People[k].Name, "Me")
		}
	}
	return "Me"
}

// A paragraph has the time of its first line in front of it. It ends when somebody speaks
// for longer than longestParagraph, or a line begins later than longestPause after the one
// before it.
const (
	longestParagraph = 30 * time.Second
	longestPause     = 10 * time.Second
)

// paragraphs puts lines together that the same person said one after the other.
func paragraphs(lines []Line) []Line {
	var all []Line
	for i, l := range lines {
		if n := len(all) - 1; n >= 0 && all[n].Speaker == l.Speaker && l.At-lines[i-1].At < longestPause && l.At-all[n].At < longestParagraph && !isMark(all[n]) && !isMark(l) {
			all[n].Text += " " + l.Text
			continue
		}
		all = append(all, l)
	}
	return all
}

func isMark(l Line) bool { return strings.HasSuffix(l.Text, "could not be written down.)") }
