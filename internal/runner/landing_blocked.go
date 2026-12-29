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
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/store"
)

// inTheWay puts into words what keeps a branch of this computer from moving.
func (l *landing) inTheWay(p *part, err error) error {
	if errors.Is(err, gitbranch.ErrMoved) {
		return errMoved
	}
	blocked, ok := errors.AsType[*gitbranch.InTheWay](err)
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
		mine, err := gitcommit.Uncommitted(l.ctx, blocked.Folder, blocked.Files)
		if err != nil {
			return err
		}
		if len(mine) == len(blocked.Files) {
			stop.Uncommitted = []store.UncommittedFiles{{Folder: blocked.Folder, Files: mine}}
		} else { // git ignores one, and does not commit it
			remedy = "Move them out of the folder"
		}
	}
	stop.Text = fmt.Sprintf("%s in %s cannot be updated because of %s. %s, then %s.", p.target, p.name(), whatIsInTheWay(blocked), remedy, l.mergeAgain())
	return &toPerson{stop}
}

func whatIsInTheWay(b *gitbranch.InTheWay) string {
	switch {
	case b.Busy:
		return "an unfinished rebase, merge or bisect"
	case len(b.Files) > 0:
		return "your uncommitted changes in " + few(b.Files)
	default:
		return "the state of the folder"
	}
}

// allBlocked is one reason of the reasons that several folders have. Its files are named only
// when the work can be merged after they are committed.
func allBlocked(blocked []error) error {
	var all store.LandingStop
	var texts, details []string
	enough := true
	for _, err := range blocked {
		one, _ := errors.AsType[*toPerson](err)
		all.Problem = one.Problem
		texts = append(texts, one.Text)
		if one.Detail != "" {
			details = append(details, one.Detail)
		}
		all.Uncommitted = append(all.Uncommitted, one.Uncommitted...)
		enough = enough && len(one.Uncommitted) > 0
	}
	all.Text, all.Detail = strings.Join(texts, "\n\n"), strings.Join(details, "\n")
	if !enough {
		all.Uncommitted = nil
	}
	return &toPerson{all}
}

// mergeAgain is what a person does when the reason is gone, by the name of the button.
func (l *landing) mergeAgain() string {
	for folder := range l.task.WorktreePaths {
		if !l.r.wayOf(l.ctx, l.home, l.task, folder).ByPull() {
			return "select Merge again"
		}
	}
	return "select Create pull request again"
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
			done, err := gitcommit.Files(ctx, in.Folder, messageFor(in.Files), in.Files)
			if err != nil {
				return &toPerson{store.LandingStop{
					Problem: store.ProblemCommit, Text: fmt.Sprintf("Git rejected the commit of your changes in %s.", filepath.Base(in.Folder)),
					Detail: err.Error(), Uncommitted: wanted,
				}}
			}
			if len(done) > 0 {
				l.note(fmt.Sprintf("Your changes in %s were committed: %s.", filepath.Base(in.Folder), strings.Join(done, ", ")))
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
	return "Update " + few(names)
}
