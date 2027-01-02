// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// inTheWay puts into words what keeps a branch of this computer from moving.
func (l *landing) inTheWay(p *share, err error) error {
	if errors.Is(err, place.ErrMoved) {
		return err
	}
	if conflict, ok := errors.AsType[*place.Conflict](err); ok { // of a branch that is synced
		return forPerson(store.ProblemConflict, nil, "%s in %s has newer commits that conflict with this work in %s. Cancel this task, then sync %s again.",
			p.target, p.name(), few(conflict.Files), p.target)
	}
	blocked, ok := errors.AsType[*place.InTheWay](err)
	if !ok {
		return err
	}
	stop := store.LandingStop{Problem: store.ProblemInTheWay}
	remedy := "Commit or stash them"
	switch {
	case blocked.Busy:
		remedy = "Finish or abort it"
	case len(blocked.Files) == 0:
		stop.Text, stop.Detail = fmt.Sprintf("Git cannot update %s in %s.", p.target, p.name()), blocked.Said
		return &toPerson{stop}
	default:
		mine, err := l.r.place.Repository(blocked.Folder).Edited(l.ctx, blocked.Files...)
		if err != nil {
			return err
		}
		if len(mine) == len(blocked.Files) {
			names := make([]string, len(mine))
			for i, file := range mine {
				names[i] = file.File
			}
			stop.Uncommitted = []store.UncommittedFiles{{Folder: blocked.Folder, Files: names}}
		} else { // git ignores one, and does not commit it
			remedy = "Move them out of the folder"
		}
	}
	stop.Text = fmt.Sprintf("%s in %s cannot be updated because of %s. %s, then %s.", p.target, p.name(), whatIsInTheWay(blocked), remedy, l.mergeAgain())
	return &toPerson{stop}
}

func whatIsInTheWay(b *place.InTheWay) string {
	switch {
	case b.Busy:
		return "an unfinished rebase, merge or bisect"
	case len(b.Files) > 0:
		return fmt.Sprintf("your uncommitted changes in %s", few(b.Files))
	default:
		return "the state of the folder"
	}
}

// allBlocked is one reason of the reasons that several folders have. Its files are named only
// when the work can be merged after they are committed.
func allBlocked(blocked []error) error {
	var all store.LandingStop
	var texts []string
	enough := true
	for _, err := range blocked {
		one, _ := errors.AsType[*toPerson](err)
		all.Problem = one.Problem
		texts = append(texts, one.Text)
		all.Uncommitted = append(all.Uncommitted, one.Uncommitted...)
		enough = enough && len(one.Uncommitted) > 0
	}
	all.Text = strings.Join(texts, "\n\n")
	if !enough {
		all.Uncommitted = nil
	}
	return &toPerson{all}
}

// mergeAgain is what a person does when the reason is gone, by the name of the button.
func (l *landing) mergeAgain() string {
	if l.goesIntoPulls() {
		return "select Retry"
	}
	return "select Retry merge"
}

// merge is what a person does with work that is as they want it, by the name of the button.
func (l *landing) merge() string {
	if !l.goesIntoPulls() {
		return "select Merge"
	}
	for folder := range l.task.WorktreePaths {
		if !l.task.Pulls[folder].IsOpen() {
			return "select Create pull request"
		}
	}
	return "select Update pull request"
}

// goesIntoPulls reports whether all of the work goes into pull requests.
func (l *landing) goesIntoPulls() bool {
	for folder := range l.task.WorktreePaths {
		if !l.r.wayOf(l.ctx, l.home, l.task, folder).ByPull() {
			return false
		}
	}
	return true
}

// commitForPerson commits the changes of the person that kept the work from its target the
// last time, when they have asked for it. It is done in the turn of the task, so that nothing
// else is moving the branch.
func (l *landing) commitForPerson() error {
	task, err := l.read()
	if err != nil {
		return err
	}
	if task.Landing == nil {
		return store.ErrNotLanding
	}
	wanted := task.Landing.Commit
	if len(wanted) == 0 {
		return nil
	}
	if err := l.step(store.StepCommit, constants.LandingStepTimeout, func(ctx context.Context) error {
		for _, in := range wanted {
			done, err := l.r.place.Repository(in.Folder).Save(ctx, place.Saving{Message: messageFor(in.Files), Files: in.Files})
			if err != nil {
				return &toPerson{store.LandingStop{
					Problem: store.ProblemCommit, Text: fmt.Sprintf("Git rejected the commit of your changes in %s.", filepath.Base(in.Folder)),
					Detail: err.Error(), Uncommitted: wanted,
				}}
			}
			if len(done) > 0 {
				l.note(fmt.Sprintf("Your changes in %s were committed: %s.", filepath.Base(in.Folder), few(done)))
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return l.store.ChangesCommitted(l.ctx, l.id)
}

// messageFor is the message for a commit of changes that only the person knows the reason of.
func messageFor(files []string) string {
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = path.Base(file)
	}
	return "Update " + first(names)
}
