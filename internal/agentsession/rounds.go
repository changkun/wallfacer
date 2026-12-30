// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"latere.ai/x/wallfacer/internal/spec"
)

// Rounds are the rounds of a workspace. The agents of several chats work in the same folders
// at the same time, and each chat has rounds of its own, with the files that its agent has
// written. Rounds are committed and undone one after another. The zero value is ready.
type Rounds struct {
	mu      sync.Mutex
	writers []*Writer
}

// Lock keeps every round from being committed or undone until unlock is called.
func (r *Rounds) Lock() (unlock func()) {
	r.mu.Lock()
	return r.mu.Unlock
}

// Undo reverts the newest round of the thread that still applies, in whichever of the places it
// is. The revert is a commit of its own with the trailers of the thread, so rounds of other
// threads stay in place and numbers keep rising.
//
// The error is ErrNothingToUndo, or wraps gitcommit.ErrConflict, after which
// nothing has changed, or gitcommit.ErrEditsStashed, after which the round is
// undone and the user's own edits are in the git stash. The workspace is set
// with either.
func (r *Rounds) Undo(ctx context.Context, places []spec.Place, thread string) (UndoneRound, error) {
	defer r.Lock()()
	undone, err := undoRound(ctx, places, thread)
	r.areThere(undone.Workspace, undone.Files)
	return undone, err
}

// areThere has every turn take files as they are now for what was there before it. One that
// writes such a file itself still finds it changed. The caller holds the rounds.
func (r *Rounds) areThere(folder string, addresses []string) {
	for _, w := range r.writers {
		steps := w.turn.named()
		for _, before := range w.before {
			if before.Folder != folder {
				continue
			}
			for _, address := range addresses {
				if w.names(before.Place, address, steps) != asWritten {
					before.Know(address)
				}
			}
		}
	}
}

// A Writer is a turn whose agent can write specs, from before it begins until its round is
// committed or given up.
//
// What it has written is found by comparing the folders with what they were before, and that
// finds what the others have written meanwhile too. So a file is of the turn whose steps name
// it, and one that no step names, as when a script wrote it, of the turn that ends last.
type Writer struct {
	turn   *Turn
	before []spec.Snapshot
	made   []NewSpec // that Wallfacer has made for the turn

	settled bool              // it is decided which files are of the turn
	has     map[specFile]bool // those that are,
	beside  map[specFile]bool // and those that Wallfacer has changed because of them
}

// specFile is a file of the specs of a workspace folder, by its address.
type specFile struct{ folder, address string }

// Writes makes a turn one that can write specs in the places. It comes before anything is
// written for the turn, and Done ends it.
func (t *Turn) Writes(ctx context.Context, places []spec.Place) *Writer {
	w := &Writer{turn: t, has: map[specFile]bool{}, beside: map[specFile]bool{}}
	defer w.rounds().Lock()()
	for _, place := range places {
		w.before = append(w.before, place.Snapshot(ctx))
	}
	w.rounds().writers = append(w.rounds().writers, w)
	return w
}

func (w *Writer) rounds() *Rounds { return w.turn.Rounds() }

// Made adds specs that Wallfacer has made for the turn, before it is settled.
func (w *Writer) Made(specs ...NewSpec) {
	defer w.rounds().Lock()()
	w.made = append(w.made, specs...)
}

// Settle decides which of the files that have changed since the turn began are of the turn, and
// returns those that can be committed. After that decision, finish changes specs because of the
// round and returns what it did in each place; it can be nil.
func (w *Writer) Settle(ctx context.Context, finish func() map[spec.Place]spec.Change) []WrittenSpecs {
	defer w.rounds().Lock()()
	w.settle()
	var changes map[spec.Place]spec.Change
	if finish != nil {
		changes = finish()
	}
	var all []WrittenSpecs
	for _, before := range w.before {
		change := changes[before.Place].And(spec.Listed(before.Place, w.madeIn(before.Folder)))
		w.takeAlong(before.Folder, change)
		files, err := before.Written(ctx)
		if err != nil {
			slog.Warn("the round's specs will not be committed", "workspace", before.Folder, "err", err)
			continue
		}
		files = slices.DeleteFunc(files, func(file string) bool { return !w.Wrote(before.Folder, file) })
		all = append(all, WrittenSpecs{Place: before.Place, files: files, by: before.By, change: change, writer: w})
	}
	return all
}

// Wrote reports whether a file of the specs of a folder is of the turn, once Settle has decided
// it.
func (w *Writer) Wrote(folder, address string) bool { return w.has[specFile{folder, address}] }

func (w *Writer) madeIn(folder string) []string {
	var paths []string
	for _, s := range w.made {
		if s.Folder == folder {
			paths = append(paths, s.Path)
		}
	}
	return paths
}

// takeAlong keeps the files that Wallfacer changes because of the round from the other turns.
// The caller holds the rounds.
func (w *Writer) takeAlong(folder string, change spec.Change) {
	for _, file := range change.Files() {
		w.beside[specFile{folder, file}] = true
	}
}

// Done ends what Writes began. What the round leaves in the folders without a commit is like an
// edit of the person from then on, which no turn that goes on takes for its own.
func (w *Writer) Done() {
	defer w.rounds().Lock()()
	w.rounds().writers = slices.DeleteFunc(w.rounds().writers, func(other *Writer) bool { return other == w })
	for _, files := range []map[specFile]bool{w.has, w.beside} {
		for f := range files {
			w.rounds().areThere(f.folder, []string{f.address})
		}
	}
}

// settle is the decision of Settle. The caller holds the rounds.
func (w *Writer) settle() {
	w.settled = true
	steps := map[*Writer]named{}
	for _, other := range w.rounds().writers {
		steps[other] = other.turn.named()
	}
	for _, before := range w.before {
		for _, file := range before.Changes() {
			if w.isOf(before.Place, file, steps) {
				w.has[specFile{before.Folder, file}] = true
			}
		}
	}
}

// isOf reports whether a file that has changed since the turn began is of the turn.
func (w *Writer) isOf(place spec.Place, file string, steps map[*Writer]named) bool {
	mine := w.names(place, file, steps[w])
	if mine == asWritten {
		return true
	}
	theirs, goesOn := notNamed, false
	for _, other := range w.rounds().writers {
		if other == w || !other.sees(place, file) {
			continue
		}
		if f := (specFile{place.Folder, file}); other.has[f] || other.beside[f] {
			return false
		}
		theirs = max(theirs, other.names(place, file, steps[other]))
		goesOn = goesOn || !other.settled
	}
	if mine != theirs {
		return mine > theirs
	}
	return !goesOn
}

// sees reports whether a file has changed since the turn began.
func (w *Writer) sees(place spec.Place, file string) bool {
	i := slices.IndexFunc(w.before, func(s spec.Snapshot) bool { return s.Place == place })
	return i >= 0 && w.before[i].Changed(file)
}

// naming is how a turn names a file, the surest last.
type naming int

const (
	notNamed  naming = iota
	inCommand        // which may only have read it
	asWritten
)

func (w *Writer) names(place spec.Place, file string, steps named) naming {
	switch {
	case steps.wrote[resolved(place.File(file))], slices.Contains(w.made, NewSpec{Path: file, Folder: place.Folder}):
		return asWritten
	case steps.runs(place.InGit(file)):
		return inCommand
	default:
		return notNamed
	}
}
