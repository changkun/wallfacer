// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"errors"
	"strings"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/store"
)

// The work of a task gets to its branch in several steps, and each is a call here. Between two of them
// a person, a hook or an agent can have a say, or the server stores how far it has come. What follows
// without that is one step.

// Landing is what is done to a copy whose work is to go somewhere else: it is committed, put on what
// others have done meanwhile, and given to the folder of the person or to another copy.
type Landing interface {
	// Pending makes what is not committed ready for a commit, and returns how much has changed in which
	// files, for somebody who writes the message. It is empty when there is nothing to commit. So a
	// caller with several copies knows that all can be read before one of them gets a commit.
	Pending(ctx context.Context) (stat string, err error)
	// Save commits what [Landing.Pending] has made ready, in the name of the person. hooks has those
	// of the repository run before. The error is a [*Refused], and the changes stay as they are.
	Save(ctx context.Context, message string, hooks bool) error
	// ReturnTo puts the branch of the task on the last commit, when an agent has left it. The error is
	// [ErrLeftBranch] when the branch has other commits. It does nothing for a plain copy.
	ReturnTo(ctx context.Context, branch string) error
	// Abandon ends what has stopped in the middle, and puts back what was there before it began. What was
	// not committed stays.
	Abandon(ctx context.Context) error

	// Fit puts the work on a commit, or for a plain copy on the files that the folder has now. In a
	// plain copy it changes nothing when the work fits, and returns what the folder gets from it.
	//
	// When the two do not fit, the error is a [*Conflict]. Nothing is half done in the copy then, and
	// what has fitted before, such as the published branch, stays in it. For a plain copy the error is a
	// [*Clash], and the other version of each file is in the copy.
	Fit(ctx context.Context, onto Onto) (Changes, error)
	// IsBack reports whether the folder has all that a plain copy has. Of any other copy the commits
	// say it, see [Targets.IsPartOf].
	IsBack(ctx context.Context) (bool, error)
	// Messages returns the messages of the commits that nobody else has yet, the oldest first. Others
	// have the base, and what is on the published branch when one is named. There are none in a plain
	// copy, whose commits nobody gets.
	Messages(ctx context.Context, base, published string) ([]string, error)
	// Reword gives the same commits these messages, one for each. Files, authors and times stay. It
	// returns the last commit, which the repository of the folder has then as after [Copy.Deliver].
	Reword(ctx context.Context, base, published string, messages []string) (tip string, err error)
	// Author is the name that a commit in the copy is from, and empty when git has none. It can be one
	// that git has from the computer, which [Versions.Person] leaves out.
	Author(ctx context.Context) string

	// Marked returns the files that have got a conflict since a commit as git has written it. One that
	// only shows what a conflict looks like does not count.
	Marked(ctx context.Context, since string) ([]string, error)
	// Resolved reports whether the two sides of a conflict are together in the copy, and then also in
	// which files something of the conflict is left.
	Resolved(ctx context.Context, conflict store.LandingConflict) (done bool, marked []string, err error)
	// Besides returns the files without a conflict that whoever has resolved it has changed all the
	// same.
	Besides(ctx context.Context, conflict store.LandingConflict) ([]string, error)
	// Undo takes back what each of some ranges of commits has changed, in this order and each in a
	// commit of its own. did is false when none of the changes is left. The error is a [*Conflict] when
	// later commits have built on one of them, and then none is undone. The copy has nothing that is not
	// committed.
	Undo(ctx context.Context, ranges []Undoing) (did bool, err error)

	// CanLand returns the error that Land would have now for the same home, and moves nothing. It has
	// none for a plain copy, whose files are compared once more when they land.
	CanLand(ctx context.Context, home Home) error
	// Land gives the folder of the person the work. What they have changed and not committed stays. A
	// branch that has the work already stays too.
	//
	// The error is [ErrMoved] when somebody was faster, an [*InTheWay], a [*NoBranch], or a [*Conflict]
	// with what a branch has got since it was synced. Nothing was changed then, but for a plain copy:
	// each file is there as a whole or not at all, and the next Fit finds the others. The end of ctx
	// does not stop a move that has begun.
	Land(ctx context.Context, home Home) error
	// Receive is Land for a copy that gets the work of another one, which fits on it. All that it has
	// is committed.
	Receive(ctx context.Context, part Part) error
}

// Onto is what work is put on.
type Onto struct {
	Commit string // the base; a plain copy has none
	Branch string // the name of the base, as an agent and the message of a merge say it
	// Published is the name of the branch at the remote that others can have the work from. When it is
	// there, it keeps every commit: the base is merged, and no commit is moved. Empty, the work
	// is put on the base in one line.
	Published string
	// Head is the last commit of the work that is in a pull request, and Merged what the host has made of
	// it. What was done after Head goes on.
	Head, Merged string
	// All has all commits count as the work that the base does not have, wherever the copy was begun.
	All bool
	// Loose has what is not committed move along. It is not committed afterwards either, also when the
	// work does not fit or the server has stopped, see [Copy.Resume].
	Loose bool
	// Copy is where a plain copy is that gets the work instead of the folder.
	Copy string
}

// Changes are what a folder without a history gets from a plain copy. They are empty for any other
// copy, whose commits say it.
type Changes struct {
	// Files are the paths that are others in the copy, also those that it has no more. What comes into
	// the copy afterwards, such as from a hook, is not among them.
	Files []string
	Diff  string // what the work has changed since the copy was made, as git writes it
}

// Home is where the work of a copy goes in the folder of the person.
type Home struct {
	Branch string // that gets the work; a plain copy has none
	Commit string // that the branch gets, and that the repository of the folder has
	// Instead is the commit of the branch whose work the other one has in another form. What the branch
	// has got since goes on top. Empty, the branch only moves to a commit that is built on its own.
	Instead string
	Files   []string // for a plain copy, those of [Changes]
}

// A Part is the work of another copy of the same folder.
type Part struct {
	Dir    string // where the copy is
	Commit string // that it has delivered; a plain copy has none
	// Files are those of [Changes] for a plain copy. They get a commit with this message.
	Files   []string
	Message string
}

// Undoing is a range of commits that is undone: those after From, up to and with To.
type Undoing struct{ From, To, Message string }

// WorkToLand is what is asked of the work of a task on its way to its branch.
type WorkToLand interface {
	// OnTarget reports whether the target has all commits of the work in a folder, here or at the remote.
	// What an agent has pushed or fetched itself counts. It is false when the target is gone.
	OnTarget(ctx context.Context, folder string) (bool, error)
	// Incoming counts the commits that the work in a folder gets when it is put on this one. It is asked
	// before that. A plain copy gets none.
	Incoming(ctx context.Context, folder, commit string) (int, error)
	// OnlyMerged reports whether the files in a folder have gone from one snapshot to a later one only
	// because the work is built on a later commit of its target now. head is the last commit that it had
	// at the first one.
	OnlyMerged(ctx context.Context, folder, head, before, after string) (bool, error)
	// LookAt returns the changes to the files that paths name, for a person to look at. They are those
	// since a commit, or without one since the work has begun, committed or not. There are none where
	// there is no copy any more.
	LookAt(ctx context.Context, folder, since string, paths look.Paths) ([]look.File, error)
}

// ErrLeftBranch is returned for a copy that is not on the branch of its task, when that has commits
// which the copy does not have.
var ErrLeftBranch = errors.New("the worktree has left its branch, which has other commits")

// A Conflict is work that does not fit on what it was to be put on.
type Conflict struct {
	Files []string // those that both sides have changed

	// The rest says to an agent what to bring together. Only [Landing.Fit] knows it.

	// Work is the last commit of the work, and With the one that it does not fit on. What was not
	// committed and moved along is in a commit of its own on top of the others there.
	Work, With string
	Branch     string // the name of With: that of the base, or the published branch
	// From is the commit after which the work begins. It is empty when git finds that by itself.
	From string
	// Merge is set when With has to be merged, because others can have the commits of the work.
	Merge bool
	// Came are the first lines of the commits that the work does not have, each after its short hash,
	// the newest first and no more than anybody reads.
	Came []string
}

func (e *Conflict) Error() string { return "conflicts in " + strings.Join(e.Files, ", ") }

// A Clash is work in a plain copy that does not fit, because somebody else has changed the same
// files. What the copy has after that is the answer to their version, and only a newer one clashes
// again.
type Clash struct{ Theirs []Theirs }

func (e *Clash) Error() string { return "somebody else has changed " + strings.Join(e.Files(), ", ") }

// Files names the files that both have changed.
func (e *Clash) Files() []string {
	files := make([]string, len(e.Theirs))
	for i, t := range e.Theirs {
		files[i] = t.File
	}
	return files
}

// Theirs is the version that somebody else has of a file.
type Theirs struct {
	File string
	At   string // where it is in the copy, beside the work; empty when they have removed the file
}
