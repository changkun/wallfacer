// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// Copies are the working copies in which agents work, and a hook now and then. The place decides
// where they are. All copies of one owner are in one room, which is theirs alone. The owner is a task,
// by its ID, or has a name that begins with [Passing].
//
// Nobody else may make, repair, move or remove a copy of the same owner at the same time: the caller
// sees to that.
type Copies interface {
	// Copy returns the working copy of a folder that is at dir. It need not be there.
	Copy(folder, dir string) Copy
	// Plan names a place for a copy of each folder, by folder, and makes none. Folders of one
	// repository get one copy, which has all of it and is that of the first.
	Plan(owner string, folders []string) (map[string]string, error)
	// Room is the folder that the copies of an owner are in, with its [TaskFolder], whose name no copy
	// gets.
	Room(owner string) string
	// Has reports whether anything is left of one of these copies, by folder. A path that does not lead
	// to a copy any more is no proof that it is gone, so the room of its owner is looked at too.
	Has(owner string, copies map[string]string) bool

	// Close removes the room of an owner with all that is in it, committed or not, and what the
	// folders hold for these copies, whose work is on a branch. None of them has to be there. What is in
	// the way in one place keeps nothing from going in the others, and is in the error.
	Close(ctx context.Context, owner string, copies map[string]string, branch string) (Leftover, error)
	// Delete deletes what was left, which can take long. It ends the programs that still work in there.
	Delete(ctx context.Context, left Leftover) error
	// Leftovers returns what nobody has deleted before the server stopped, and the rooms of the owners
	// that are [Passing]. It is asked before there are any new ones.
	Leftovers(ctx context.Context) ([]Leftover, error)

	// Kept returns the tasks that have a room. It can return some with an error.
	Kept(ctx context.Context) ([]uuid.UUID, error)
	// Sizes returns how many bytes the room of each task takes, and what is there besides. It reads
	// all of it, which can take a few seconds.
	Sizes(ctx context.Context) (tasks map[uuid.UUID]int64, others int64, err error)

	// DropBranches removes the branches that earlier versions have made for tasks in the repository
	// of a folder. It returns those that stay, because they have work that is nowhere else.
	DropBranches(ctx context.Context, folder string) (stay []string, err error)
}

// Passing begins the name of an owner that is no task, and whose copies nobody needs after a restart.
const Passing = "after-"

// Leftover names files that were taken out of the way and are still to be deleted. It is empty when
// there are none.
type Leftover string

// A Copy is a folder of the person once more, for somebody to work in. That of a folder in a
// repository has the commits of the repository and branches of its own, so its files can go and come
// back. That of any other folder is a copy of its files with a history that begins there, see Plain.
//
// Unless it says otherwise, nothing may work in the copy while a method changes it.
type Copy interface {
	CopiedFiles
	Landing

	// Plain reports whether the work is, or would be, in a copy of the files of a folder without a
	// history. The commits of such a copy mean nothing anywhere else.
	Plain() bool
	// Stands says what there is of the copy.
	Stands(ctx context.Context) Standing

	// Make makes a copy where there is none. The work begins at a commit that the repository of the
	// folder has, or without one at what the person has checked out. It returns the branch that
	// the work goes back onto: the one of the origin, or the one that is checked out when there is no
	// commit. A plain copy has neither a commit nor such a branch. One of another copy that has no
	// commit to begin at is plain too, also when the folder has a history by now. Nothing stays of one
	// that fails.
	Make(ctx context.Context, of Origin, commit string) (target string, err error)
	// Open has the files there, in order and with what was not committed. It writes those that were put
	// away, mends a copy that is damaged as far as its work can still be found, and changes nothing in
	// one that is in order. The error is [ErrLost] when there is nothing that the work could be made
	// from.
	Open(ctx context.Context, of Origin) error
	// Refresh is Open for somebody who is about to work there, and brings in what is new in the folder
	// of the person: its branches, its tags and its settings. The work stays as it is. What a program
	// that was killed has locked is free again. A copy that has lost its history is not mended.
	Refresh(ctx context.Context, of Origin) error
	// Resume puts a copy in order in which something was under way when the server stopped: its files
	// are there, nothing is locked, and what was set aside is back. It does nothing for a plain copy.
	Resume(ctx context.Context) error
	// TakeOver makes a copy of what an earlier version has made for the work, with the files as they
	// are, and writes none. It does nothing where there is no such thing.
	TakeOver(ctx context.Context, of Origin) error
	// Drop removes one copy from a room whose others stay. Nobody has worked in it yet.
	Drop(ctx context.Context, branch string) error

	// Deliver gives the last commit to the repository of the folder, with all that it builds on, and
	// returns it. So another copy can begin there, and the folder can get it. No branch of the person
	// changes. A plain copy has nothing to give, and the commit is empty.
	Deliver(ctx context.Context) (commit string, err error)
	// Whole says why a commit would not have all of the work that is there: an [Unfinished] or a
	// [Nested].
	Whole(ctx context.Context) error

	// Note returns what was noted about the files, and nothing once they were written anew: what git
	// ignores, such as installed packages, does not come back with them.
	Note(ctx context.Context) ([]byte, error)
	// SetNote keeps a note for as long as the files are there.
	SetNote(ctx context.Context, note []byte) error
	// Ignore keeps a folder at the top of the copy out of every commit, without a word of it in the
	// work. It does nothing for one of an earlier version, whose rules are those of the person.
	Ignore(ctx context.Context, name string) error
}

// CopiedFiles are the files of a working copy, committed or not. Those that git ignores do not count.
// The names of files are their paths in the copy, with slashes.
type CopiedFiles interface {
	// Snapshot names the files as they are now. Two with the same name have the same files. It can be
	// asked while somebody works there, and changes nothing that they could see.
	Snapshot(ctx context.Context) (string, error)
	// Differ returns the files that are others in a later snapshot, also those that are gone, and the
	// ones that are new in it.
	Differ(ctx context.Context, before, after string) (changed, added []string, err error)
	// LastChange returns when one of these files was changed last, and a zero time for none. One that is
	// deleted counts by the folder that it was in.
	LastChange(ctx context.Context, files ...string) (time.Time, error)
	// TakeBack gives the files of a snapshot that are others now, or gone, the content that they had.
	// It returns them, and those that are new since, which stay.
	TakeBack(ctx context.Context, snapshot string) (changed, added []string, err error)
	// PutBack gives the copy the last commit and the files that it had, and removes all others. Without
	// a snapshot the files are those of the commit. A commit is named as for [Versions].
	PutBack(ctx context.Context, commit, snapshot string) error
}

// Standing is what there is of a working copy.
type Standing int

// What there can be of a working copy.
const (
	Missing Standing = iota // nothing
	Away                    // the work. The files were put away, or not all of them were written
	Damaged                 // files that have lost their history, or the way to it
	InOrder                 // all of it
)

// ErrLost is returned for a working copy of which there is nothing left that the work could be made
// from.
var ErrLost = errors.New("the working copy is gone")

// An Origin is what a copy is made from and for. A copy that is there is mended with it.
type Origin struct {
	Branch string // that the work is on; only the copy has it
	Target string // that the work goes back onto; empty for the one that the person has checked out
	// From is where another copy of the folder is, whose files this one begins with when there is no
	// commit. It is empty for the files that are in the folder.
	From string
	// Begins is the commit after which the work begins, when that is before the one that the copy is
	// made at: the commits between them are the work already. It is empty for all other copies.
	Begins string
}

// NoBranch is returned when the work of a task has nowhere to go, because its branch is gone.
type NoBranch struct{ Folder, Branch string }

func (e *NoBranch) Error() string {
	return fmt.Sprintf("%s has no branch %s any more", e.Folder, e.Branch)
}

// Unfinished is why a commit would not have all of the work: a command of git has stopped in the
// middle and waits for somebody to go on.
type Unfinished struct{ Command, Folder string }

func (e *Unfinished) Error() string {
	return fmt.Sprintf("git %s is not finished in %s", e.Command, filepath.Base(e.Folder))
}

// Nested is why a commit would not have all of the work: there are repositories inside the working copy
// of a folder, whose files it would leave out.
type Nested struct {
	Folder string
	Inside []string
}

func (e *Nested) Error() string {
	return fmt.Sprintf("%s has repositories of their own inside: %s", filepath.Base(e.Folder), strings.Join(e.Inside, ", "))
}

// CopiedWork is what there is of a task in its working copies, whether their files are there or away.
type CopiedWork interface {
	// CopyWith returns where the copy is that has the files of a folder, which can be that of another
	// folder of the same repository. It is empty when there is none.
	CopyWith(folder string) string
	// Target is the branch that the work in a folder goes onto: the one that is stored with the task,
	// or else the one that the person has checked out.
	// Its name is there also with an error, when only the commits cannot be read.
	Target(ctx context.Context, folder string) (Target, error)
	// Begins returns the commit after which the changes in a folder begin. The error is a [NoBranch]
	// when nothing says so any more, because the target is gone.
	Begins(ctx context.Context, folder string) (commit string, err error)
	// Changed returns the files in a folder that are others than where the work begins, committed or
	// not, in the order of their names. Work that has no history in common with its target has no such
	// place, which is an error here and not in Begins.
	Changed(ctx context.Context, folder string) ([]string, error)
	// Commits returns what was committed in a folder since the work has begun, the first one first.
	// Those that are known come without their patch. The error is [ErrLost] when there is no copy.
	Commits(ctx context.Context, folder string, known ...string) ([]TaskCommit, error)
	// Replaced returns those of some commits that the history of the work in a folder does not have
	// any more, because they were written anew.
	Replaced(ctx context.Context, folder string, commits ...string) ([]string, error)
	// Unsaved says what would be lost if the copies were closed: work that no branch of the person has,
	// or that was not brought into a folder without a history. It is nil when there is nothing.
	Unsaved(ctx context.Context) error
	// CanGo reports whether files are on the disk that could come back after PutAway.
	CanGo() bool
	// OnlyHere returns the files, by folder, that git ignores, that somebody seems to have made and
	// that the person does not have: PutAway would lose them. The error is [ErrFilesOnlyHere] when one
	// of the copies is plain.
	OnlyHere(ctx context.Context) (map[string][]string, error)
	// PutAway takes the files of all copies from the disk until [Copy.Open] is asked for them. What was
	// not committed is kept, and only what git ignores is lost. Nothing goes when one of them could not
	// come back whole: the error is [ErrFilesOnlyHere], an [Unfinished] or a [Nested]. Whenever files
	// went, something is left to delete, also with another error.
	PutAway(ctx context.Context) (Leftover, error)
}

// ErrFilesOnlyHere is returned when files are not put away, because nothing could write them again:
// those of a plain copy, and of one whose repository is gone.
var ErrFilesOnlyHere = errors.New("the files of the task are nowhere else")

// A Target is the branch that work goes onto, with the commits that it is at. Each is empty where there is
// no such branch.
type Target struct {
	Branch string
	Here   string // in the repository of the person
	Remote string // at the remote, as of the last fetch
	// Follows is the name that the branch has at the remote, which is its own unless the person has set
	// another one. It is always there, so that two targets are the same when nothing has moved.
	Follows string
}

// On returns the commits that work with this way to land builds on. Where the branch is only at the
// remote, that one counts in any case.
func (t Target) On(land shipchoice.Land) []string {
	switch {
	case t.Here == "" && t.Remote == "":
		return nil
	case t.Here == "", t.Remote != "" && land.ByPull():
		return []string{t.Remote}
	case t.Remote == "" || land == shipchoice.LandHere:
		return []string{t.Here}
	default:
		return []string{t.Here, t.Remote}
	}
}

// TaskCommit is a commit of a task.
type TaskCommit struct {
	Hash    string
	Subject string
	Author  string
	At      time.Time // when it was written first, which a rebase keeps
	Patch   string    // what it changes, as git writes it, of no more than anybody reads
	Cut     bool      // the patch is longer, and its end is missing
}
