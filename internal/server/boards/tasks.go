// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/teamboard"
)

type task struct {
	ID       string   `db:"id"`
	Board    string   `db:"board"`
	Title    string   `db:"title"`
	Text     string   `db:"text"`
	Criteria string   `db:"criteria"`
	Project  string   `db:"project"`
	Tags     []string `db:"tags"`
	Needs    []string `db:"needs"`
	Files    string   `db:"files"` // JSON, or empty

	Reporter string `db:"reporter"`
	Owner    string `db:"owner"`
	Computer string `db:"computer"` // on which the owner works on it
	Asked    string `db:"asked"`
	AskedBy  string `db:"asked_by"`

	Status      teamboard.Status `db:"status"`
	Since       time.Time        `db:"since"`
	NeedsPerson bool             `db:"needs_person"`
	Pulls       []string         `db:"pulls"`
	Work        string           `db:"work"` // JSON, or empty

	Position  int64     `db:"position"`
	Version   int64     `db:"version"`
	ChangedBy string    `db:"changed_by"`
	Messages  int64     `db:"messages"`
	LastBy    string    `db:"last_by"`
	LastAt    time.Time `db:"last_at"`

	Gone     bool      `db:"gone"`
	Leaves   time.Time `db:"leaves"` // when the board does not show it any more
	Revision int64     `db:"revision"`
	Created  time.Time `db:"created"`
}

type entry struct {
	ID     string    `db:"id"`
	Board  string    `db:"board"`
	Task   string    `db:"task"`
	Person string    `db:"person"`
	What   string    `db:"what"`
	Other  string    `db:"other"`
	Text   string    `db:"text"`
	At     time.Time `db:"at"`
}

// inOrder puts what happened first before the rest. Two things can happen at one moment of a
// clock, and the ID of the later one is the greater one then.
func inOrder(a, b entry) int { return cmp.Or(a.At.Compare(b.At), strings.Compare(a.ID, b.ID)) }

const (
	mostTasks    = 10_000 // of a board, with those that are over
	mostMessages = 500    // of a task
	// step is how far the places of two tasks in the backlog are apart, so that others
	// fit in between.
	step = 1 << 20
)

// seenBy returns what the card of the task says to somebody.
func (k task) seenBy(c Caller) teamboard.Task {
	carried := teamboard.Nowhere
	if k.Owner == c.Person && k.Computer != "" {
		carried = teamboard.Elsewhere
		if k.Computer == c.Computer {
			carried = teamboard.Here
		}
	}
	v := teamboard.Task{
		ID: k.ID, Title: cmp.Or(k.Title, firstLine(k.Text)), Reporter: k.Reporter, Owner: k.Owner, Carried: carried, Asked: k.Asked, AskedBy: k.AskedBy,
		Project: k.Project, Tags: k.Tags, Needs: k.Needs,
		Status: k.Status, Since: k.Since, NeedsPerson: k.NeedsPerson, Pulls: k.Pulls,
		Position: k.Position, Version: k.Version, ChangedBy: k.ChangedBy, Messages: int(k.Messages), LastBy: k.LastBy,
		HasWork: k.Work != "" && k.Owner == "", Gone: k.Gone,
	}
	if k.Messages > 0 {
		v.LastAt = k.LastAt
	}
	if k.isOver() {
		v.Leaves = k.Leaves
	}
	return v
}

// longestLine is how much of its text stands for the title of a task without one.
const longestLine = 80

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(strings.TrimLeft(line, "#"))
	if letters := []rune(line); len(letters) > longestLine {
		return strings.TrimSpace(string(letters[:longestLine-1])) + "…"
	}
	return line
}

// onTask changes a task of a board that the caller sees.
func (b *Boards) onTask(ctx context.Context, c Caller, board, id string, work func(tx, *seenBoard, *task) error) error {
	return b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		k, err := t.task(ctx, board, id)
		if err != nil {
			return err
		}
		if err := work(t, at, &k); err != nil {
			return err
		}
		return t.keep(ctx, at, k)
	})
}

func (t tx) task(ctx context.Context, board, id string) (task, error) {
	k, err := tasks.One(ctx, t, "id", id)
	if err == nil && (k.Board != board || k.Gone) {
		err = ErrNotFound
	}
	return k, err
}

// keep stores a task that has changed with its board.
func (t tx) keep(ctx context.Context, at *seenBoard, k task) error {
	k.Revision = at.Revision
	return tasks.Put(ctx, t, k)
}

func (t tx) note(ctx context.Context, k *task, what teamboard.What, other, text string) error {
	id, err := uuid.NewV7() // see inOrder
	if err != nil {
		return err
	}
	return entries.Put(ctx, t, entry{ID: id.String(), Board: k.Board, Task: k.ID, Person: t.Person, What: string(what), Other: other, Text: text, At: t.now})
}

// Task returns all of a task.
func (b *Boards) Task(ctx context.Context, c Caller, board, id string) (d teamboard.Detail, err error) {
	err = b.view(ctx, c, func(t tx) error {
		if _, err := t.board(ctx, board); err != nil {
			return err
		}
		k, err := t.task(ctx, board, id)
		if err != nil {
			return err
		}
		d = teamboard.Detail{
			Task: k.seenBy(c), Entries: []teamboard.Entry{}, Work: []teamboard.Work{},
			Wrote: teamboard.Text{Title: k.Title, Text: k.Text, Criteria: k.Criteria, Project: k.Project, Tags: k.Tags, Needs: k.Needs},
		}
		if d.Wrote.Files, err = t.filesOf(ctx, k); err != nil {
			return err
		}
		if k.Work != "" {
			if err := json.Unmarshal([]byte(k.Work), &d.Work, jsonopt.Read); err != nil {
				return fmt.Errorf("read the work of a task: %w", err)
			}
		}
		all, err := entries.Find(ctx, t, "task", id)
		slices.SortFunc(all, inOrder)
		for _, e := range all {
			d.Entries = append(d.Entries, teamboard.Entry{ID: e.ID, Person: e.Person, What: teamboard.What(e.What), Other: e.Other, Text: e.Text, At: e.At})
		}
		return err
	})
	return d, err
}

// Write puts a new task on a board, at the end of the backlog.
func (b *Boards) Write(ctx context.Context, c Caller, board string, n teamboard.NewTask) (teamboard.Task, error) {
	text, ok := n.Text.Cleaned()
	if !ok {
		return teamboard.Task{}, ErrText
	}
	stands := teamboard.Standing{Status: teamboard.Backlog, Pulls: []string{}}
	// Only the computer that has a task can say which one it is and how it stands.
	if carried := n.ID != ""; carried {
		if uuid.Validate(n.ID) != nil || c.Computer == "" || !n.Mine || n.Standing == nil {
			return teamboard.Task{}, ErrInvalid
		}
		if stands, ok = n.Standing.Cleaned(); !ok {
			return teamboard.Task{}, ErrInvalid
		}
	}
	var made task
	err := b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		all, err := tasks.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		if was, err := tasks.Find(ctx, t, "id", n.ID); err != nil {
			return err
		} else if len(was) > 0 {
			made = was[0]
			if made.Board == board && made.Owner == c.Person && made.Computer == c.Computer && !made.Gone {
				return nil
			}
			return ErrInvalid
		}
		if len(all) >= mostTasks {
			return ErrTooMany
		}
		if err := checkNeeds(all, "", text.Needs); err != nil {
			return err
		}
		made = task{
			ID: cmp.Or(n.ID, uuid.NewString()), Board: board, Reporter: c.Person, Pulls: []string{}, Position: last(all) + step,
			Version: 1, ChangedBy: c.Person, Created: t.now, LastAt: t.now, Leaves: never,
		}
		if err := made.write(text); err != nil {
			return err
		}
		if stands.Since.IsZero() {
			stands.Since = t.now
		}
		made.stand(stands, t.now)
		if err := t.keep(ctx, at, made); err != nil { // before its entries, which refer to it
			return err
		}
		if err := t.note(ctx, &made, teamboard.Wrote, "", ""); err != nil {
			return err
		}
		switch {
		case n.Mine:
			made.Owner, made.Computer = c.Person, c.Computer
		case n.Ask != "":
			if err := t.ask(ctx, at, &made, n.Ask); err != nil {
				return err
			}
		}
		return t.keep(ctx, at, made)
	})
	return made.seenBy(c), err
}

func last(all []task) (position int64) {
	for _, k := range all {
		position = max(position, k.Position)
	}
	return position
}

func (k *task) write(text teamboard.Text) error {
	k.Title, k.Text, k.Criteria, k.Project, k.Tags, k.Needs = text.Title, text.Text, text.Criteria, text.Project, text.Tags, text.Needs
	return k.takeFiles(text.Files)
}

// Edit changes what a person wrote. Everybody can while nobody works on the task, and its
// owner always.
func (b *Boards) Edit(ctx context.Context, c Caller, board, id string, change teamboard.TextChange) (teamboard.Task, error) {
	text, ok := change.Cleaned()
	if !ok {
		return teamboard.Task{}, ErrText
	}
	var changed task
	err := b.onTask(ctx, c, board, id, func(t tx, at *seenBoard, k *task) error {
		if k.Status != teamboard.Backlog && !at.may(c, teamboard.ActWork, k.held()) {
			return ErrAtWork
		}
		if k.Version != change.Version {
			return ErrMoved
		}
		all, err := tasks.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		if err := checkNeeds(all, id, text.Needs); err != nil {
			return err
		}
		before := *k
		if err := k.write(text); err != nil {
			return err
		}
		k.Version++
		k.ChangedBy = c.Person
		changed = *k
		if k.Files != before.Files {
			if err := t.dropFiles(ctx, all, before, *k); err != nil {
				return err
			}
		}
		if k.Text == before.Text && k.Criteria == before.Criteria && k.Files == before.Files {
			return nil
		}
		return t.noteChange(ctx, k)
	})
	return changed.seenBy(c), err
}

// sameChange is how long somebody can go on with a text before it counts as another
// change of it.
const sameChange = 10 * time.Minute

func (t tx) noteChange(ctx context.Context, k *task) error {
	all, err := entries.Find(ctx, t, "task", k.ID)
	if err != nil {
		return err
	}
	if len(all) > 0 {
		if e := slices.MaxFunc(all, inOrder); e.Person == t.Person && (e.What == string(teamboard.Changed) || e.What == string(teamboard.Wrote)) && t.now.Sub(e.At) < sameChange {
			return nil
		}
	}
	return t.note(ctx, k, teamboard.Changed, "", "")
}

// Move gives a task of the backlog the place behind another one, or the first with an
// empty after.
func (b *Boards) Move(ctx context.Context, c Caller, board, id, after string) error {
	return b.onTask(ctx, c, board, id, func(t tx, at *seenBoard, k *task) error {
		if k.Status != teamboard.Backlog {
			return ErrAtWork
		}
		all, err := tasks.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		line := slices.DeleteFunc(all, func(o task) bool { return o.Status != teamboard.Backlog || o.Gone || o.ID == id })
		slices.SortFunc(line, func(a, b task) int { return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.ID, b.ID)) })
		place := slices.IndexFunc(line, func(o task) bool { return o.ID == after }) + 1
		if after != "" && place == 0 {
			return ErrNoPlace
		}
		if place, free := between(line, place); free {
			k.Position = place
			return nil
		}
		// There is no room left between the two, so all get new places.
		for i := range line {
			line[i].Position = int64(i+1) * step
			if i >= place {
				line[i].Position += step
			}
			if err := t.keep(ctx, at, line[i]); err != nil {
				return err
			}
		}
		k.Position = int64(place+1) * step
		return nil
	})
}

// between returns a position before line[place] and behind the one before it, and false
// when there is none.
func between(line []task, place int) (position int64, free bool) {
	if place == len(line) {
		return last(line) + step, true
	}
	next := line[place].Position
	if place == 0 {
		return next - step, true
	}
	before := line[place-1].Position
	return before + (next-before)/2, next-before > 1
}

// Withdraw takes a task off a board that nobody works on.
func (b *Boards) Withdraw(ctx context.Context, c Caller, board, id string) error {
	return b.onTask(ctx, c, board, id, func(t tx, at *seenBoard, k *task) error {
		held, err := t.heldOf(ctx, k)
		switch {
		case err != nil:
			return err
		case !at.may(c, teamboard.ActWithdraw, held):
			return ErrNotYours
		case k.Owner != "" && k.Owner != c.Person:
			return ErrTaken
		case k.Status != teamboard.Backlog || k.Computer != "":
			return ErrAtWork
		}
		before := *k
		if err := k.write(teamboard.Text{Tags: []string{}, Needs: []string{}}); err != nil {
			return err
		}
		k.Gone, k.Work, k.Asked = true, "", ""
		all, err := tasks.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		if err := t.dropFiles(ctx, all, before, *k); err != nil {
			return err
		}
		for _, o := range all {
			if o.ID != id && slices.Contains(o.Needs, id) {
				o.Needs = slices.DeleteFunc(slices.Clone(o.Needs), func(need string) bool { return need == id })
				o.Version++
				o.ChangedBy = c.Person
				if err := t.keep(ctx, at, o); err != nil {
					return err
				}
			}
		}
		return entries.Remove(ctx, t, "task", id)
	})
}

// Say puts a message on a task.
func (b *Boards) Say(ctx context.Context, c Caller, board, id, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > teamboard.LongestMessage {
		return ErrMessage
	}
	return b.onTask(ctx, c, board, id, func(t tx, _ *seenBoard, k *task) error {
		if k.Messages >= mostMessages {
			return ErrTooMany
		}
		k.Messages++
		k.LastBy, k.LastAt = c.Person, t.now
		return t.note(ctx, k, teamboard.Said, "", text)
	})
}

// checkNeeds refuses tasks that are not on the board, and those that wait for the one
// with this id themselves.
func checkNeeds(all []task, id string, needs []string) error {
	of := make(map[string][]string, len(all))
	for _, k := range all {
		if !k.Gone {
			of[k.ID] = append([]string{}, k.Needs...)
		}
	}
	seen := map[string]bool{}
	var waits func(needs []string) bool
	waits = func(needs []string) bool {
		return slices.ContainsFunc(needs, func(need string) bool {
			if need == id || seen[need] {
				return need == id
			}
			seen[need] = true
			return waits(of[need])
		})
	}
	for _, need := range needs {
		if of[need] == nil {
			return ErrInvalid
		}
	}
	if id != "" && waits(needs) {
		return ErrCircle
	}
	return nil
}
