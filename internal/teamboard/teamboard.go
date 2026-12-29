// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package teamboard is what a server and the computers of a team say to each other
// about the boards that the team shares. The consoles of both get the same.
package teamboard

import (
	"time"

	"latere.ai/x/wallfacer/internal/attachment"
)

// A Board is one that a team shares.
//
//ts:export SharedBoard
type Board struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"` // the ID of a person, who can have left since
	// Repositories are those that it is about, in the form of coordinator.NormalizeRemoteURL.
	Repositories []string `json:"repositories"`
	// KeysDue is set for its owner when the keys in the repositories are to be new ones.
	KeysDue bool `json:"keys_due,omitzero"`
}

// Boards are those that a person sees.
//
//ts:export SharedBoards
type Boards struct {
	Boards []Board `json:"boards"`
}

// A View is a board as the person who asks sees it.
//
//ts:export SharedBoardView
type View struct {
	Board Board  `json:"board"`
	You   string `json:"you"` // the ID of the person who asks
	// People are those who see the board, and those whom its tasks name.
	People []Person `json:"people"`
	// Revision is that of the board. What has changed since is asked for with it.
	Revision int64 `json:"revision"`
	// Projects are all that the board is divided into. The first one is only among them when
	// somebody has changed it.
	Projects []Project `json:"projects"`
	// NotesAt is the revision at which a note of the board changed last, and 0 without any.
	NotesAt int64 `json:"notes_at"`
	// Whole is set when Tasks are all that there are, and not only those that have
	// changed since the revision that was asked for.
	Whole bool   `json:"whole"`
	Tasks []Task `json:"tasks"`
	// Rights is the table of who may do what, see [Rights].
	Rights RightsTable `json:"rights"`
}

// A Person is one of a board.
//
//ts:export BoardPerson
type Person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Picture string `json:"picture,omitempty"`
	// Sees is whether they see the board now, for which a computer of theirs has to be on
	// at least once a day. Somebody else can still have a task on it.
	Sees bool `json:"sees"`
	// Gone is set for somebody who has left the organization, or whom the host does not let read
	// the code any more. They hold nothing on the board, whatever still names them.
	Gone bool `json:"gone,omitzero"`
}

// A Project is one goal on a board, as internal/project has it on a computer.
//
//ts:export BoardProject
type Project struct {
	ID   string `json:"id"` // empty for the first one
	Name string `json:"name"`
	Goal string `json:"goal"`
	// Lead is who leads it, by their ID, which only the server says. It is empty for the first
	// one, which is led by the owner of the board.
	Lead    string        `json:"lead"`
	Specs   []ProjectSpec `json:"specs"`
	Created time.Time     `json:"created,omitzero"`
	Closed  time.Time     `json:"closed,omitzero"` // zero while it is open
	// Version grows with each change. One that is written names the version it was made from,
	// and 0 when it is new.
	Version int64 `json:"version"`
}

// NewLead says who leads a project from now on.
//
//ts:export NewProjectLead
type NewLead struct {
	Person string `json:"person"`
}

// A ProjectSpec is a spec of a project, with those below it.
//
//ts:export BoardProjectSpec
type ProjectSpec struct {
	Repository string `json:"repository"` // as in [Board]
	Path       string `json:"path"`       // in the repository
}

// A Status is the state of a task that a computer can say it is in.
//
//ts:export BoardTaskStatus
type Status string

// The states, which are those of store.TaskStatus.
const (
	Backlog    Status = "backlog"
	InProgress Status = "in_progress"
	Waiting    Status = "waiting"
	Committing Status = "committing"
	Done       Status = "done"
	Failed     Status = "failed"
	Cancelled  Status = "cancelled"
)

// A Task is what the card of a task says.
//
//ts:export BoardTask
type Task struct {
	ID       string `json:"id"`
	Title    string `json:"title"` // the beginning of the text until it has one
	Reporter string `json:"reporter"`
	Owner    string `json:"owner"` // empty for nobody
	// Carried is where the agent of the owner works. Only the owner is told whether it is
	// the computer that asks.
	Carried Carried `json:"carried"`
	// Asked is who was asked to take it, by AskedBy. It is empty once they have answered.
	Asked   string `json:"asked"`
	AskedBy string `json:"asked_by"`

	Project string   `json:"project"` // the ID of its project, and empty for the first one
	Tags    []string `json:"tags"`
	Needs   []string `json:"needs"` // the IDs of the tasks that have to be done before it

	Standing
	Position int64 `json:"position"` // in the backlog, the first is the lowest
	// Version grows when the text, or what else a person writes, changes. ChangedBy did it last.
	Version   int64  `json:"version"`
	ChangedBy string `json:"changed_by"`

	Messages int       `json:"messages"` // how many there are
	LastBy   string    `json:"last_by"`  // who wrote the last one
	LastAt   time.Time `json:"last_at,omitzero"`
	// HasWork is set while there is work of somebody before that a new owner goes on with.
	HasWork bool `json:"has_work"`
	// Leaves is when a task that is over is not shown any more. Nobody is told once it has come.
	Leaves time.Time `json:"leaves,omitzero"`
	// Gone is set for a task that is not on the board any more.
	Gone bool `json:"gone,omitzero"`
}

// HasLeft reports whether the board does not show the task any more.
func (k Task) HasLeft(now time.Time) bool {
	return k.Gone || !k.Leaves.IsZero() && !now.Before(k.Leaves)
}

// Carried is where a task is worked on.
//
//ts:export BoardTaskCarried
type Carried string

// The places.
const (
	Nowhere   Carried = ""          // no computer has it yet
	Here      Carried = "here"      // the computer that asks
	Elsewhere Carried = "elsewhere" // another one
)

// Standing is what the computer on which a task is worked on says about it.
type Standing struct {
	Status      Status    `json:"status"`
	Since       time.Time `json:"since"` // when it was written, its agent started, or it came to rest
	NeedsPerson bool      `json:"needs_person"`
	Pulls       []string  `json:"pulls"` // the addresses of its pull requests
}

// A Detail is all of a task.
//
//ts:export BoardTaskDetail
type Detail struct {
	Task
	Wrote   Text    `json:"wrote"`
	Entries []Entry `json:"entries"` // the first one first
	Work    []Work  `json:"work"`
}

// An Entry is something that happened to a task.
//
//ts:export BoardEntry
type Entry struct {
	ID     string `json:"id"`
	Person string `json:"person"` // who did it
	What   What   `json:"what"`
	// Other is the person whom it concerns, such as who was asked. It is empty for most.
	Other string    `json:"other,omitempty"`
	Text  string    `json:"text,omitempty"` // of a message
	At    time.Time `json:"at"`
}

// What is the kind of an entry.
//
//ts:export BoardEntryKind
type What string

// The kinds.
const (
	Said      What = "said"      // wrote a message
	Wrote     What = "wrote"     // the task
	Changed   What = "changed"   // its text
	Asked     What = "asked"     // somebody to take it
	Declined  What = "declined"  // that
	Took      What = "took"      // it, from Other if there was an owner
	GaveBack  What = "gave_back" // it, so that nobody owns it
	Started   What = "started"
	Finished  What = "finished"
	CalledOff What = "called_off"
)

// Work is what an owner before has done in a repository, as the host has it.
//
//ts:export BoardWork
type Work struct {
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	Commit     string `json:"commit"`
	Target     string `json:"target"` // the branch that it is for
	Pull       *Pull  `json:"pull,omitzero"`
}

// A Pull is the pull request that work is in.
//
//ts:export BoardPull
type Pull struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Head   string `json:"head"` // the last commit that was pushed for it
}

// Text is what a person writes of a task.
//
//ts:export BoardTaskText
type Text struct {
	Title    string   `json:"title"` // empty for one that has none yet
	Text     string   `json:"text"`
	Criteria string   `json:"criteria"` // when it is done
	Project  string   `json:"project"`
	Tags     []string `json:"tags"`
	Needs    []string `json:"needs"`
	Files    []File   `json:"files"` // those that go with the text
}

// A File goes with a text. The server has it before the text names it, or there is no room.
//
//ts:export BoardFile
type File struct {
	attachment.File
	// Missing is set by the server for a file that it does not have.
	Missing bool `json:"missing,omitzero"`
}

// A NewTask is one that somebody writes.
//
//ts:export NewBoardTask
type NewTask struct {
	Text
	// Mine makes whoever writes it the owner. Otherwise Ask is who should take it, or empty.
	Mine bool   `json:"mine,omitzero"`
	Ask  string `json:"ask,omitempty"`
	// ID and Standing are those of a task that is on a computer already, and ID is empty for
	// any other one. To write it a second time changes nothing.
	ID string `json:"id,omitempty"`
	*Standing
}

// A TextChange replaces what a person wrote.
//
//ts:export BoardTextChange
type TextChange struct {
	Text
	// Version is the one that was changed. When somebody else has changed it since, this
	// change is refused.
	Version int64 `json:"version"`
}

// An OwnerChange is about who carries a task.
//
//ts:export BoardOwnerChange
type OwnerChange struct {
	Do OwnerStep `json:"do"`
	// To is who is asked to take it, with Ask and, if anybody is, with GiveBack.
	To string `json:"to,omitempty"`
	// From is the owner from whom it is taken, with Take, and empty for a task without one.
	// When it has another owner by now, nothing is taken.
	From string `json:"from,omitempty"`
	Work []Work `json:"work,omitempty"` // what is given back with the task
}

// OwnerStep is what a person does about the owner of a task.
//
//ts:export BoardOwnerStep
type OwnerStep string

// The steps.
const (
	Take     OwnerStep = "take"
	Ask      OwnerStep = "ask"
	Decline  OwnerStep = "decline"
	GiveBack OwnerStep = "give_back"
	Carry    OwnerStep = "carry" // on the computer that asks, for a task that one owns
)

// A Place is that of a task in the backlog: behind another one, or the first when After is
// empty.
//
//ts:export BoardTaskPlace
type Place struct {
	After string `json:"after"`
}

// A Message is what somebody says about a task.
//
//ts:export BoardMessage
type Message struct {
	Text string `json:"text"`
}

// A Note is one that somebody has shared with all who see a board.
type Note struct {
	ID string `json:"id"`
	NoteText
	SharedBy  string `json:"shared_by"`
	ChangedBy string `json:"changed_by"`
	Version   int64  `json:"version"`
}

// NoteText is what a note says. What was recorded and who said it stays with its author.
type NoteText struct {
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"` // when it was said
	People  []string  `json:"people"`
	Project string    `json:"project"`
}

// A NoteChange replaces what a note says. Version is the one that was changed, and 0 for a
// note that is shared now.
type NoteChange struct {
	NoteText
	Version int64 `json:"version"`
}

// NoteVersions names all notes of a board. A computer asks for those that it does not have so.
type NoteVersions struct {
	Notes []NoteVersion `json:"notes"`
}

// A NoteVersion is a note without what it says.
type NoteVersion struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}

// A BoardChange gives a board another name or another owner. What is empty stays.
//
//ts:export SharedBoardChange
type BoardChange struct {
	Name  string `json:"name,omitempty"`
	Owner string `json:"owner,omitempty"`
}

// A NewBoard is one that a person shares. Keys are those that their computer has pushed,
// by the repository.
type NewBoard struct {
	ID   string            `json:"id"`
	Name string            `json:"name"`
	Keys map[string]string `json:"keys"`
}

// Found is what a computer has found at the hosts of its repositories.
type Found struct {
	// Keys are those in each repository that the person can read, by the board.
	Keys map[string]map[string]string `json:"keys"`
	// Refused are the repositories that their hosts do not let the person read.
	Refused []string `json:"refused"`
}

// NewKeys are those that take the place of the ones that a board has.
type NewKeys struct {
	Keys map[string]string `json:"keys"`
}

// A Notice is the frame in which a server says that something is new, and nothing about
// what it is. The computer asks for that.
type Notice struct {
	Type string `json:"type"`
}

// The types of a notice: something is new on a board that the person sees, and there are
// new keys in the repositories of the organization, for boards or for comments.
const (
	FrameNews = "boards"
	FrameKeys = "board-keys"
)
