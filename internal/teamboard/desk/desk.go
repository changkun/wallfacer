// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package desk keeps the tasks of a workspace in step with a board that a team shares.
//
// The workspace has only the tasks that its person works on here, and the desk knows the
// others from the server. It compares the two sides and never repeats what has happened, so
// it makes no difference whether there was a network meanwhile.
package desk

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// A Desk is a workspace that shows a board of a team.
type Desk struct {
	board string
	at    *client.Client
	tasks *store.Store
	here  Workspace

	step    sync.Mutex      // held while the sides are compared
	over    bool            // the workspace does not show the board any more
	refused map[string]bool // the tasks with which the server did not go along, until it is asked again
	settled settled
	notes   notes.Folder
	written atomic.Bool // a note here can say something that the others do not know

	mu       sync.Mutex
	state    State
	proven   time.Time // when the server was shown the keys last
	view     teamboard.View
	cards    map[string]card // those that are gone, too
	changes  int64           // how often something changed
	cleared  int64           // the change with which all cards went
	revision int64
	notesAt  int64 // the revision with which the notes here are in step, and 0 before
}

type card struct {
	teamboard.Task
	changed int64 // see Desk.changes
}

// A Workspace is the side of this computer, as far as it is more than its tasks.
type Workspace interface {
	// Stands says how a task stands, for others.
	Stands(context.Context, *store.Task) teamboard.Standing
	// Begin makes a task here, which goes on with the work of whoever had it before.
	Begin(context.Context, store.TaskCreateOptions, []teamboard.Work) error
	// HandOver readies what was done on a task for another computer, and says where that
	// finds it.
	HandOver(context.Context, *store.Task) ([]teamboard.Work, error)
	// LetGo ends the work on a task that is somebody else's now. What was done here is
	// needed no more when it was handed over.
	LetGo(ctx context.Context, t *store.Task, handedOver bool) error
	// Repositories returns the folders of the workspace, each by the repository that it is a
	// clone of.
	Repositories() map[string]string
	// SharesSpecs reports whether others get the specs of a folder with its repository.
	SharesSpecs(folder string) bool
	// Changed is called when there is something new on the board.
	Changed()
}

// State says whether the board can be shown and changed.
//
//ts:export TeamBoardState
type State string

// The states.
const (
	Asking State = "asking" // the server has not answered yet
	Here   State = "here"
	Away   State = "away" // the server cannot be reached, and what is shown is what it said last
	Gone   State = "gone" // the board was taken down, or the person does not see it any more
	Left   State = "left" // this computer is not connected with the server of the board
)

// News is what a page is told of the board.
//
//ts:export TeamBoardNews
type News struct {
	State State          `json:"state"`
	View  teamboard.View `json:"view"`
}

// New returns the desk of a workspace that shows the board with this ID.
func New(board string, at *client.Client, tasks *store.Store, here Workspace) *Desk {
	return &Desk{board: board, at: at, tasks: tasks, here: here, state: Asking, cards: map[string]card{}, refused: map[string]bool{}, notes: notes.Of(tasks.DataDir())}
}

// Board returns the ID of the board.
func (d *Desk) Board() string { return d.board }

// provenFor is for how long a board that the server does not name is not there. The keys are
// shown each hour. After a longer time, as when the computer was asleep, the server has
// forgotten them and names the board again once it has seen them.
const provenFor = 2 * time.Hour

// Prove says when the server has been shown the keys of the boards last. A board that it does
// not name although it has just seen them is not there for the person.
func (d *Desk) Prove(at time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.proven = at.Round(0) // the other clock stands still while a computer is asleep
}

// News returns what has changed since the change that is given, and all with 0, and the
// number of the last change.
func (d *Desk) News(since int64) (News, int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, now := News{State: d.state, View: d.view}, time.Now()
	n.View.Whole = since == 0 || since < d.cleared
	n.View.NotesAt = d.notesAt // a page can read them here from then on
	n.View.Tasks = []teamboard.Task{}
	for _, c := range d.cards {
		if n.View.Whole && !c.HasLeft(now) || !n.View.Whole && c.changed > since {
			n.View.Tasks = append(n.View.Tasks, c.Task)
		}
	}
	slices.SortFunc(n.View.Tasks, func(a, b teamboard.Task) int { return strings.Compare(a.ID, b.ID) })
	return n, d.changes
}

// Person returns the name of somebody on the board.
func (d *Desk) Person(id string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.view.People {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

// Open returns the IDs of the tasks of a project that are not over.
func (d *Desk) Open(project string) (ids []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, c := range d.cards {
		if c.Project == project && !c.Gone && !c.IsOver() {
			ids = append(ids, id)
		}
	}
	return ids
}

// WaitsForOthers reports whether a task of somebody else has to be over before this one can
// start. While that is not known, it waits.
func (d *Desk) WaitsForOthers(t *store.Task) bool {
	if !t.IsOn(d.board) {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.ContainsFunc(t.Shared.Needs, func(need string) bool {
		c, known := d.cards[need]
		return known && !c.Gone && !c.IsOver() || !known && d.revision == 0
	})
}

// GiveBack leaves a task of the person to somebody, or with an empty to to whoever takes it,
// together with what was done here. When that fails, the task stays theirs.
func (d *Desk) GiveBack(ctx context.Context, id, to string) error {
	d.step.Lock()
	defer d.step.Unlock()
	change := teamboard.OwnerChange{Do: teamboard.GiveBack, To: to}
	r, err := d.gather(ctx)
	if err != nil {
		return err
	}
	t := r.mine[id]
	if t == nil { // no work has begun
		return r.goesToOthers(ctx, id, change)
	}
	// First, so that nothing goes on with it by itself meanwhile.
	if err := r.leave(ctx, t); err != nil {
		return err
	}
	work, err := d.here.HandOver(ctx, t)
	if err == nil {
		change.Work = work
		err = r.goesToOthers(ctx, id, change)
	}
	if err != nil {
		return errors.Join(err, d.tasks.SetShared(ctx, t.ID, t.Shared))
	}
	if err := errors.Join(r.waitForOther(ctx, t), d.here.LetGo(ctx, t, true)); err != nil {
		logger.Handler.WarnContext(ctx, "a task that was handed over is still here", "task", t.ID, "error", err)
	}
	return nil
}

// goesToOthers gives a task back on the board. The card says so at once: by one that still
// names the person, the next comparison would begin the task here once more, with the work
// that was handed over.
func (r *round) goesToOthers(ctx context.Context, id string, change teamboard.OwnerChange) error {
	k, err := r.at.Own(ctx, r.board, id, change)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes++
	r.Desk.cards[id] = card{k, r.changes}
	return nil
}

// Say puts a message of the person on a task that is here.
func (d *Desk) Say(ctx context.Context, t *store.Task, text string) error {
	return d.at.Say(ctx, d.board, t.Shared.ID, text)
}

// Move puts a task of the backlog that is here behind another one, or first when after is
// nil. The order is that of the board.
func (d *Desk) Move(ctx context.Context, t, after *store.Task) error {
	behind := ""
	if after != nil {
		behind = after.Shared.ID
	}
	return d.at.Move(ctx, d.board, t.Shared.ID, behind)
}

// Leave has the tasks here be those of the person alone, and nothing is in step afterwards.
// The ones that are theirs on the board go back to the team first, without the work, which
// stays here. The notes that the person has shared stay with the team, too.
func (d *Desk) Leave(ctx context.Context) error {
	d.step.Lock()
	defer d.step.Unlock()
	r, err := d.gather(ctx)
	if err != nil {
		return err
	}
	if err := r.resign(ctx); err != nil {
		return err
	}
	if err := d.releaseNotes(func(notes.Note) bool { return true }); err != nil {
		return err
	}
	d.over = true
	for i := range r.all {
		if t := &r.all[i]; t.Shared != nil && t.Shared.Board == d.board {
			if err := d.tasks.SetShared(ctx, t.ID, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// resign gives back every task that the person has here. There is nothing to say about a
// board that they do not see any more.
func (r *round) resign(ctx context.Context) error {
	_, _, cards := r.now()
	for id := range r.mine {
		if c := cards[id]; c.ID == "" || c.Gone || c.IsOver() {
			continue
		}
		_, err := r.at.Own(ctx, r.board, id, teamboard.OwnerChange{Do: teamboard.GiveBack})
		if errors.Is(err, joining.ErrGone) || errors.Is(err, client.ErrNoServer) {
			return nil
		}
		if _, refused := errors.AsType[*joining.Refusal](err); err != nil && !refused { // that one is not theirs any more
			return err
		}
	}
	return nil
}

// look asks the server what is new.
func (d *Desk) look(ctx context.Context) error {
	d.mu.Lock()
	after := d.revision
	d.mu.Unlock()
	v, err := d.at.Look(ctx, d.board, after)
	return d.hear(ctx, v, err)
}

// hear keeps what the server has said, and tells of it when it is news.
func (d *Desk) hear(ctx context.Context, v teamboard.View, err error) error {
	d.mu.Lock()
	was := d.state
	news := d.take(v, err)
	state := d.state
	d.mu.Unlock()
	if state != was && err != nil {
		logger.Handler.InfoContext(ctx, "the board of the team is not up to date", "board", d.board, "state", state, "error", err)
	}
	if news {
		d.here.Changed()
	}
	return err
}

// take keeps what the server has answered, and reports whether that is news. The caller
// holds mu.
func (d *Desk) take(v teamboard.View, err error) (news bool) {
	state := Here
	switch {
	case err == nil:
	case client.IsRefused(err, "not_found"):
		if state = Asking; time.Since(d.proven) < provenFor {
			state = Gone
		}
	case errors.Is(err, joining.ErrGone), errors.Is(err, client.ErrNoServer):
		state = Left
	default:
		state = Away
	}
	moved := state != d.state
	d.state = state
	if state == Gone || state == Left {
		// Who does not see the board any more does not see what was on it either.
		if !moved {
			return false
		}
		d.changes++
		d.cards, d.view, d.revision, d.cleared = map[string]card{}, teamboard.View{Board: d.view.Board, People: []teamboard.Person{}}, 0, d.changes
		return true
	}
	if err != nil {
		if moved {
			d.changes++
		}
		return moved
	}
	if !moved && v.Revision == d.revision && samePeople(d.view, v) {
		return false
	}
	d.changes++
	if v.Whole {
		d.cards, d.cleared = map[string]card{}, d.changes
	}
	for _, k := range v.Tasks {
		d.cards[k.ID] = card{k, d.changes}
	}
	d.view, d.revision = v, v.Revision
	d.view.Tasks = nil // which are the cards
	return true
}

func samePeople(a, b teamboard.View) bool { return slices.Equal(a.People, b.People) }

// now returns the board as it is known, with its tasks by their IDs.
func (d *Desk) now() (state State, view teamboard.View, cards map[string]teamboard.Task) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cards = maps.Collect(func(yield func(string, teamboard.Task) bool) {
		for id, c := range d.cards {
			if !yield(id, c.Task) {
				return
			}
		}
	})
	return d.state, d.view, cards
}
