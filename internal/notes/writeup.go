// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/prompts"
)

// Why a note cannot be written up now.
var (
	ErrWriting = errors.New("the note is being written up")
	ErrWritten = errors.New("the note is written up already")
	ErrEmpty   = errors.New("the note has nothing to write up")
)

// longestPart is how many words an agent gets at once. That is what fits into 200,000
// tokens with room for the answer.
const longestPart = 100_000

// Begin says in a note that it is being written up from now on. [Folder.WriteUp] has to
// follow.
func (f Folder) Begin(id string) (Note, error) {
	return f.change(id, func(n *Note) error {
		switch {
		case n.IsCopy():
			return ErrNotYours
		case n.WriteUp.State == Writing:
			return ErrWriting
		case n.WriteUp.State == Written:
			return ErrWritten
		case n.Text == "" && !n.Transcript:
			return ErrEmpty
		}
		n.WriteUp.become(Writing, "")
		return nil
	})
}

// Plan says in a note that it is to be written up without being asked again. While
// something of its sound is not in the transcript, that is once it is there: whoever
// has the sound written down looks for [Planned] when nothing more comes from it.
// Otherwise [Folder.Begin] can follow at once.
//
// already is true when that was planned before. Then whoever had the sound written down has
// found it planned, too, if the note that is returned waits for no more sound.
func (f Folder) Plan(id string) (n Note, already bool, err error) {
	n, err = f.change(id, func(n *Note) error {
		already = n.WriteUp.State == Planned
		if n.WriteUp.State == NotWritten || n.WriteUp.State == Failed {
			n.WriteUp.become(Planned, "")
		}
		return nil
	})
	return n, already, err
}

// Unplan takes back what [Folder.Plan] has said.
func (f Folder) Unplan(id string) error {
	_, err := f.change(id, func(n *Note) error {
		n.WriteUp.unplan()
		return nil
	})
	return err
}

func (w *WriteUp) unplan() {
	if w.State == Planned {
		w.State, w.Since = NotWritten, time.Time{}
	}
}

// Interrupt says in every note for which an agent was writing that this has ended
// without a result. It is for a server that starts, when no agent is at work yet.
func (f Folder) Interrupt() error {
	changing.Lock()
	defer changing.Unlock()
	all, err := f.all()
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range all {
		if n.WriteUp.State != Writing && n.Brief.State != Writing {
			continue
		}
		if n.WriteUp.State == Writing {
			n.WriteUp.become(Failed, ask.Interrupted)
		}
		if n.Brief.State == Writing {
			n.Brief.State, n.Brief.Problem, n.Brief.Since = Failed, ask.Interrupted, time.Now()
		}
		errs = append(errs, f.writeRecord(n.ID, n.Record))
	}
	return errors.Join(errs...)
}

// failed says in a note why it was not written up. One that was deleted meanwhile needs
// no word.
func (f Folder) failed(id string, why ask.Problem) error {
	_, err := f.change(id, func(n *Note) error {
		n.WriteUp.become(Failed, why)
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// WriteUp has an agent write up a note after [Folder.Begin], in place of an earlier write-up.
// What the person has typed, also meanwhile, stays below it. known are the open tasks and the specs of the
// workspace, so that nothing is proposed twice.
//
// When it fails, the note says why, and the error is for the log.
func (f Folder) WriteUp(ctx context.Context, id string, agent ask.Agent, known []Link) error {
	n, err := f.Read(id)
	if err != nil {
		return err
	}
	lines, err := f.Lines(id)
	if err != nil {
		return errors.Join(err, f.failed(id, ask.NoAnswer))
	}
	w := writer{agent: agent, event: eventText(n.Event), known: known, mark: ask.Mark()}
	a, err := w.write(ctx, saidIn(n, lines))
	if err != nil {
		return errors.Join(err, f.failed(id, ask.ProblemOf(err)))
	}
	if err := f.finish(id, len(lines), a, known); err != nil {
		return errors.Join(err, f.failed(id, ask.NotSaved))
	}
	return nil
}

// labelsOf names what there is already, for an agent that answers with one of the names. Nobody
// uses such a name for something else.
func labelsOf(known []Link) []string {
	labels := make([]string, len(known))
	for i, link := range known {
		labels[i] = fmt.Sprintf("known-%s-%d", link.Kind, i+1)
	}
	return labels
}

// saidIn is everything that a note has to be written up from. That is an earlier write-up, too,
// once the person has changed the note: a correction would be lost with it.
func saidIn(n Note, lines []Line) string {
	var parts []string
	before, typed := n.parts()
	if before != "" && n.Version != n.WriteUp.After {
		parts = append(parts, "An earlier summary, which this person may have corrected:\n\n"+before)
	}
	if typed != "" {
		parts = append(parts, "What this person typed:\n\n"+typed)
	}
	if len(lines) > 0 {
		parts = append(parts, "The transcript:\n\n"+written(lines))
	}
	return strings.Join(parts, "\n\n")
}

func eventText(e *calendar.Event) string {
	if e == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%s\n%s\n%s\n%s", oneLine(e.Title), e.Start.Format("Monday, 2 January 2006, 15:04"), strings.Join(namesOf(e.People), ", "), e.Text))
}

// A writer has one note written up.
type writer struct {
	agent ask.Agent
	event string
	known []Link
	mark  string
}

// write asks the agent, in parts when there is more than it reads at once.
func (w writer) write(ctx context.Context, said string) (answer, error) {
	parts := partsOf(said, longestPart)
	answers := make([]answer, len(parts))
	for i, part := range parts {
		var err error
		if answers[i], err = w.ask(ctx, prompts.NoteData{Part: i + 1, Parts: len(parts), Said: part}); err != nil {
			return answer{}, fmt.Errorf("part %d of %d: %w", i+1, len(parts), err)
		}
	}
	if len(parts) == 1 {
		return answers[0], nil
	}
	data, err := json.Marshal(answers, jsonopt.Write)
	if err != nil {
		return answer{}, err
	}
	a, err := w.ask(ctx, prompts.NoteData{Together: true, Said: string(data)})
	if err != nil {
		return answer{}, fmt.Errorf("put %d parts together: %w", len(parts), err)
	}
	return a, nil
}

// ask asks for one answer.
func (w writer) ask(ctx context.Context, d prompts.NoteData) (answer, error) {
	d.Mark, d.Event, d.Most = w.mark, w.event, mostEntries
	for i, label := range labelsOf(w.known) {
		d.Known = append(d.Known, label+": "+oneLine(w.known[i].Title))
	}
	return ask.For(ctx, w.agent,
		func(wrong string) string { d.Wrong = wrong; return prompts.Default.Note(d) },
		func(text string) (answer, error) { return parseAnswer(text, w.known) })
}

// finish puts an answer into the note. heard is how many lines the agent knew.
func (f Folder) finish(id string, heard int, a answer, known []Link) error {
	changing.Lock()
	defer changing.Unlock()
	n, err := f.read(id)
	if err != nil {
		return err
	}
	transcript, err := f.load(id, transcriptFile)
	if err != nil {
		return err
	}
	_, typed := n.parts()
	lines, said := readLines(transcript), letters(typed)
	for _, l := range lines {
		said += letters(l.Text)
	}
	content := join(cmp.Or(n.Title, a.Title), withMine(a.text(), typed))
	n.WriteUp = WriteUp{State: Written, Since: time.Now(), Before: n.Version, After: versionOf(content)}
	if len(lines) != heard {
		n.WriteUp.State = NotWritten // it goes on, and the rest can be written up too
	}
	n.Proposals = append(n.Proposals, proposalsOf(a.Todo, said, n.Proposals, known)...)
	// The text goes first: without it, the note would call itself written up.
	if err := f.write(id, textFile, content); err != nil {
		return err
	}
	if err := f.writeRecord(id, n.Record); err != nil {
		return err
	}
	f.renewIndex()
	return nil
}

// proposalsOf makes proposals of what there is to do, without those that the note has.
// said is the letters of everything that was said.
func proposalsOf(todo []toDo, said string, has []Proposal, known []Link) []Proposal {
	labels := labelsOf(known)
	var all []Proposal
	for _, t := range todo {
		title := letters(t.Title)
		if slices.ContainsFunc(slices.Concat(has, all), func(p Proposal) bool { return letters(p.Title) == title }) {
			continue
		}
		p := Proposal{ID: uuid.NewString()[:8], Kind: t.Kind, Title: t.Title, Prompt: t.Prompt, For: t.For, Source: sentenceOf(t.Source)}
		p.Found = isIn(said, p.Source)
		k := slices.Index(labels, t.Same)
		if k < 0 {
			k = slices.IndexFunc(known, func(l Link) bool { return letters(l.Title) == title })
		}
		if k >= 0 {
			same := known[k]
			if same.Kind == KindTask {
				same.Title = ""
			}
			p.Same = &same
		}
		all = append(all, p)
	}
	return all
}
