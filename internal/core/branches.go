// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
)

var (
	failGitBranchName = failure.New(failure.Invalid, "git_branch_name_invalid",
		"Enter a valid branch name, without spaces, two dots in a row or a dash at the start.")
	// FailGitUnfinished is a folder in which git waits for the person.
	FailGitUnfinished = failure.New(failure.Conflict, "git_operation_in_progress",
		"A rebase, merge, cherry-pick or revert is in progress in this folder. Finish or abort it first.")
	// FailGitLanding is a repository in which work lands for longer than a person waits.
	FailGitLanding = failure.New(failure.Conflict, "git_work_lands",
		"A task is being merged in this repository. Try again in a moment.")
	failGitListBranches = failure.New(failure.Fault, "git_branches_failed",
		"The branches could not be listed.")
	failGitCheckout = failure.New(failure.Conflict, "git_checkout_failed",
		"The branch was not switched.")
	failGitCreateBranch = failure.New(failure.Conflict, "git_create_branch_failed",
		"The branch was not created.")
)

const (
	// landingWait is how long the person waits for work that lands before they hear of it.
	landingWait = 10 * time.Second
	// switchLimit ends a git that waits for something nobody can give.
	switchLimit = 2 * time.Minute
)

// IsRepository reports whether git can be asked about a folder.
func (a *App) IsRepository(folder string) bool { return a.place.Repository(folder).Exists() }

// HasCommit reports whether the repository of a folder has anything to work on.
func (a *App) HasCommit(folder string) bool { return a.place.Repository(folder).HasCommit() }

// Branches returns the branches of a folder, and the one that is checked out, which is empty when
// none is.
func (a *App) Branches(ctx context.Context, folder string) (names []string, current string, refused *Refusal) {
	repo := a.place.Repository(folder)
	names, err := repo.Branches(ctx)
	if err != nil {
		return nil, "", &Refusal{Failure: failGitListBranches, Cause: err}
	}
	current, _ = repo.Branch(ctx) // the list is of use without it
	return names, current, nil
}

// SwitchBranch checks out a branch in the folder of the person, and makes it first when create is
// set. Tasks work in copies of their own and do not mind; only the moment in which work lands has to
// be over. Git goes on when the page that asked is closed, because it would stop in the middle.
func (b *Board) SwitchBranch(ctx context.Context, folder, branch string, create bool) *Refusal {
	if !isBranchName(branch) {
		return &Refusal{Failure: failGitBranchName}
	}
	release, err := b.HoldLine(ctx, folder, landingWait)
	if err != nil {
		return &Refusal{Failure: FailGitLanding, Cause: err}
	}
	defer release()
	repo := b.place.Repository(folder)
	if unfinished, err := repo.Unfinished(ctx); err != nil {
		return &Refusal{Failure: failure.Internal, Cause: err}
	} else if unfinished {
		return &Refusal{Failure: FailGitUnfinished}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), switchLimit)
	defer cancel()
	logger.Git.Info("switch branch", "workspace", folder, "branch", branch, "create", create)
	return notSwitched(repo.Switch(ctx, branch, create), create)
}

// notSwitched says why a branch is not checked out, in the words of git, and nothing when it is.
func notSwitched(err error, create bool) *Refusal {
	if err == nil {
		return nil
	}
	answer := &Refusal{Failure: failGitCheckout, Cause: err}
	if create {
		answer.Failure = failGitCreateBranch
	}
	if refused, ok := errors.AsType[*place.Refused](err); ok {
		answer.Details = map[string]any{"output": refused.Output}
	}
	return answer
}

// isBranchName refuses what git would take for an option or for a range of commits. The name is an
// argument of a command, in which nothing separates it from the options.
func isBranchName(name string) bool {
	return name != "" && !strings.Contains(name, "..") && !strings.ContainsAny(name, " \t\n\r") && !strings.HasPrefix(name, "-")
}
