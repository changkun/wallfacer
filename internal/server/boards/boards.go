// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package boards keeps the boards that a team shares: what people write about work, who
// carries it and how it stands. The work itself stays on their computers and at the host.
//
// It holds the rules and not only the records. A board is there for those who can read
// all of its repositories, which they show by the keys that are in these repositories, see
// internal/boardkey. To anybody else it is refused with [ErrNotFound], as one that does not
// exist. That somebody belongs to the organization is for the caller to find out first.
package boards

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// The reasons to refuse something. A caller tells them apart to say what the person can
// do about it.
var (
	ErrNotFound  = tables.ErrNotFound
	ErrInvalid   = errors.New("a program asks for something that cannot be")
	ErrText      = errors.New("the text of a task is missing or too long")
	ErrMessage   = errors.New("the message is missing or too long")
	ErrNotOwner  = errors.New("only the owner of the board may do this")
	ErrTooMany   = errors.New("there are too many")
	ErrNoRoom    = errors.New("the files take up all the room of the board")
	ErrTaken     = errors.New("the task has an owner")
	ErrNotYours  = errors.New("the task has another owner")
	ErrAtWork    = errors.New("the task has begun or is over")
	ErrElsewhere = errors.New("another computer has the work of the task")
	ErrMoved     = errors.New("somebody has changed the text since")
	ErrNoPlace   = errors.New("the task that another one was to follow is not in the backlog")
	ErrCannotSee = errors.New("this person does not see the board")
	ErrCircle    = errors.New("the tasks would wait for each other")
	ErrProject   = errors.New("the name or the goal of the project cannot be")
	ErrNote      = errors.New("the note is too long")
	ErrOvertaken = errors.New("somebody has changed it since")
	ErrNotShared = errors.New("somebody else has shared the note")
)

const (
	// proofCounts is how long somebody sees a board after a computer of theirs has shown
	// its keys.
	proofCounts = 24 * time.Hour
	// keysLast is how old the keys of a board become before there are new ones.
	keysLast = 24 * time.Hour
	// overIsNews is how long a board shows a task that is over.
	overIsNews = 7 * 24 * time.Hour

	mostBoards       = 100
	mostRepositories = 20
	mostProjects     = 200   // of a board
	mostNotes        = 5_000 // of a board
)

// never is when a task that is not over leaves the board.
var never = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// Boards is safe for use by several requests at once.
type Boards struct {
	store   tables.Store
	people  *directory.Directory
	changed *pubsub.Hub[Change]
}

// A Change says that something is new on a board, and who saw the board at that moment.
type Change struct {
	Board, Org string
	People     map[string]bool // by their IDs
}

// New returns the boards that are kept in store, for the organizations of people.
func New(store tables.Store, people *directory.Directory) *Boards {
	return &Boards{store: store, people: people, changed: pubsub.NewHub[Change]()}
}

// Subscribe tells of each change, until the returned function is called.
func (b *Boards) Subscribe() (<-chan pubsub.Sequenced[Change], func()) {
	id, changes := b.changed.Subscribe()
	return changes, func() { b.changed.Unsubscribe(id) }
}

// A Caller is a member of an organization who does something.
type Caller struct {
	Org, Person string
	Computer    string // the ID of the one that they do it with, or empty for a browser
}

// A record is what is kept of a board.
type record struct {
	ID       string    `db:"id"`
	Org      string    `db:"org"`
	Name     string    `db:"name"`
	Owner    string    `db:"owner"`
	Revision int64     `db:"revision"`
	NotesAt  int64     `db:"notes_at"` // the revision at which a note changed last
	Renewed  time.Time `db:"renewed"`  // when its keys were made
	Created  time.Time `db:"created"`
}

type repository struct {
	ID         string `db:"id"`
	Board      string `db:"board"`
	Repository string `db:"repository"`
	Key        string `db:"key"` // a hash
}

// A reader is a computer that has shown all keys of a board.
type reader struct {
	ID       string    `db:"id"`
	Board    string    `db:"board"`
	Computer string    `db:"computer"`
	Person   string    `db:"person"`
	Shown    time.Time `db:"shown"`
}

func (r reader) counts(now time.Time) bool { return now.Sub(r.Shown) < proofCounts }

var (
	boards       = tables.Table[record]{Name: "boards"}
	repositories = tables.Table[repository]{Name: "board_repositories"}
	readers      = tables.Table[reader]{Name: "board_readers"}
	tasks        = tables.Table[task]{Name: "board_tasks"}
	entries      = tables.Table[entry]{Name: "board_entries"}
	projects     = tables.Table[project]{Name: "board_projects"}

	// Two types for one table: the content of a file and the text of a note are only read when
	// somebody wants to have them.
	files        = tables.Table[file]{Name: "board_files"}
	filesKept    = tables.Table[keptFile]{Name: "board_files"}
	sharedNotes  = tables.Table[sharedNote]{Name: "board_notes"}
	noteVersions = tables.Table[noteVersion]{Name: "board_notes"}
)

// A tx is what a view or a change of the boards works with, for one caller at one time.
type tx struct {
	tables.Rows
	Caller
	now time.Time
}

func (b *Boards) view(ctx context.Context, c Caller, read func(tx) error) error {
	return b.store.View(ctx, func(r tables.Rows) error { return read(tx{r, c, now()}) })
}

// change can call the function more than once.
func (b *Boards) change(ctx context.Context, c Caller, work func(tx) error) error {
	return b.store.Change(ctx, func(r tables.Rows) error { return work(tx{r, c, now()}) })
}

// onBoard changes a board that the caller sees, and tells those who look at it.
func (b *Boards) onBoard(ctx context.Context, c Caller, id string, work func(tx, *seenBoard) error) error {
	change := Change{Board: id, Org: c.Org}
	err := b.change(ctx, c, func(t tx) error {
		at, err := t.board(ctx, id)
		if err != nil {
			return err
		}
		at.Revision++
		if err := work(t, &at); err != nil {
			return err
		}
		change.People = at.seenBy
		return boards.Put(ctx, t, at.record)
	})
	if err == nil {
		b.changed.Publish(change)
	}
	return err
}

// A seenBoard is one that the caller sees, with everybody who does.
type seenBoard struct {
	record
	seenBy map[string]bool // by the ID of the person
}

// board returns a board that the caller sees.
func (t tx) board(ctx context.Context, id string) (seenBoard, error) {
	at, err := boards.One(ctx, t, "id", id)
	if err != nil {
		return seenBoard{}, err
	}
	if at.Org != t.Org {
		return seenBoard{}, ErrNotFound
	}
	sees, err := t.seenBy(ctx, id)
	if err == nil && !sees[t.Person] {
		err = ErrNotFound
	}
	return seenBoard{at, sees}, err
}

// seenBy returns the people who see a board now.
func (t tx) seenBy(ctx context.Context, id string) (map[string]bool, error) {
	all, err := readers.Find(ctx, t, "board", id)
	sees := map[string]bool{}
	for _, r := range all {
		if r.counts(t.now) {
			sees[r.Person] = true
		}
	}
	return sees, err
}

func (t tx) describe(ctx context.Context, at record) (teamboard.Board, error) {
	of, err := repositories.Find(ctx, t, "board", at.ID)
	d := teamboard.Board{ID: at.ID, Name: at.Name, Owner: at.Owner, Repositories: make([]string, 0, len(of))}
	for _, r := range of {
		d.Repositories = append(d.Repositories, r.Repository)
	}
	slices.Sort(d.Repositories)
	d.KeysDue = at.Owner == t.Person && t.now.Sub(at.Renewed) >= keysLast
	return d, err
}

// List returns the boards that the caller sees, by name.
func (b *Boards) List(ctx context.Context, c Caller) (list []teamboard.Board, err error) {
	err = b.view(ctx, c, func(t tx) error {
		list, err = t.list(ctx)
		return err
	})
	return list, err
}

func (t tx) list(ctx context.Context) ([]teamboard.Board, error) {
	mine, err := readers.Find(ctx, t, "person", t.Person)
	if err != nil {
		return nil, err
	}
	list, seen := []teamboard.Board{}, map[string]bool{}
	for _, r := range mine {
		if seen[r.Board] || !r.counts(t.now) {
			continue
		}
		seen[r.Board] = true
		at, err := boards.One(ctx, t, "id", r.Board)
		if err != nil {
			return nil, err
		}
		if at.Org != t.Org {
			continue
		}
		d, err := t.describe(ctx, at)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	slices.SortFunc(list, func(a, b teamboard.Board) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return list, nil
}

// Look returns a board with the tasks that have changed after a revision, and with 0
// all of them.
func (b *Boards) Look(ctx context.Context, c Caller, id string, after int64) (teamboard.View, error) {
	v := teamboard.View{You: c.Person}
	var at seenBoard
	err := b.view(ctx, c, func(t tx) (err error) {
		if at, err = t.board(ctx, id); err != nil {
			return err
		}
		if v.Board, err = t.describe(ctx, at.record); err != nil {
			return err
		}
		if after > at.Revision { // it is of another database
			after = 0
		}
		v.Revision, v.NotesAt, v.Whole = at.Revision, at.NotesAt, after == 0
		if v.Projects, err = t.projects(ctx, id); err != nil {
			return err
		}
		changed, err := tasks.News(ctx, t, "board", id, after, t.now)
		if err != nil {
			return err
		}
		v.Tasks = make([]teamboard.Task, 0, len(changed))
		for _, k := range changed {
			if !k.Gone || !v.Whole { // whoever asks for news can still have it, however long ago they asked last
				v.Tasks = append(v.Tasks, k.seenBy(c))
			}
		}
		return nil
	})
	if err != nil {
		return teamboard.View{}, err
	}
	slices.SortFunc(v.Tasks, func(a, b teamboard.Task) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.ID, b.ID))
	})
	v.People, err = b.name(ctx, c, at.seenBy, append(mentioned(v.Tasks), v.Board.Owner))
	return v, err
}

func mentioned(list []teamboard.Task) (people []string) {
	for _, k := range list {
		people = append(people, k.Reporter, k.Owner, k.Asked, k.AskedBy, k.ChangedBy, k.LastBy)
	}
	return people
}

// name returns those who see a board and are in the organization, and others that
// something on it names.
func (b *Boards) name(ctx context.Context, c Caller, sees map[string]bool, others []string) ([]teamboard.Person, error) {
	members, err := b.people.Within(ctx, c.Org)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, id := range others {
		if _, known := members[id]; !known && id != "" && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	known, err := b.people.People(ctx, missing)
	if err != nil {
		return nil, err
	}
	list := []teamboard.Person{}
	add := func(p directory.Person, sees bool) {
		list = append(list, teamboard.Person{ID: p.ID, Name: p.Name, Picture: p.Picture, Sees: sees})
	}
	for id, p := range members {
		if sees[id] || slices.Contains(others, id) {
			add(p, sees[id])
		}
	}
	for _, p := range known {
		add(p, false)
	}
	slices.SortFunc(list, func(a, b teamboard.Person) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return list, nil
}

// Rename gives a board another name.
func (b *Boards) Rename(ctx context.Context, c Caller, id, name string) error {
	name, err := directory.CleanName(name)
	if err != nil {
		return err
	}
	return b.asOwner(ctx, c, id, func(_ tx, at *seenBoard) error {
		at.Name = name
		return nil
	})
}

// HandOn makes somebody else who sees the board its owner. When its owner has left the
// organization, anybody who sees it can make themselves the owner.
func (b *Boards) HandOn(ctx context.Context, c Caller, id, to string) error {
	return b.asOwner(ctx, c, id, func(_ tx, at *seenBoard) error {
		if !at.seenBy[to] {
			return ErrCannotSee
		}
		at.Owner = to
		return nil
	})
}

// asOwner changes a board for its owner, or for anybody who sees it when its owner has
// left the organization.
func (b *Boards) asOwner(ctx context.Context, c Caller, id string, work func(tx, *seenBoard) error) error {
	members, err := b.people.Within(ctx, c.Org)
	if err != nil {
		return err
	}
	return b.onBoard(ctx, c, id, func(t tx, at *seenBoard) error {
		if _, stays := members[at.Owner]; at.Owner != c.Person && stays {
			return ErrNotOwner
		}
		return work(t, at)
	})
}

// TakeDown removes a board with all that is on it. What its members work on stays on
// their computers.
func (b *Boards) TakeDown(ctx context.Context, c Caller, id string) error {
	members, err := b.people.Within(ctx, c.Org)
	if err != nil {
		return err
	}
	change := Change{Board: id, Org: c.Org}
	err = b.change(ctx, c, func(t tx) error {
		at, err := t.board(ctx, id)
		if err != nil {
			return err
		}
		change.People = at.seenBy
		if _, stays := members[at.Owner]; at.Owner != c.Person && stays {
			return ErrNotOwner
		}
		return cmp.Or(
			sharedNotes.Remove(ctx, t, "board", id), projects.Remove(ctx, t, "board", id), files.Remove(ctx, t, "board", id), entries.Remove(ctx, t, "board", id), tasks.Remove(ctx, t, "board", id),
			readers.Remove(ctx, t, "board", id), repositories.Remove(ctx, t, "board", id),
			boards.Remove(ctx, t, "id", id))
	})
	if err == nil {
		b.changed.Publish(change)
	}
	return err
}

// now is the time as the database keeps it.
func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }
