// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// How an agent gets to know what became of its work on the host, when a person
// presses for it.

var (
	failBranchPasses = failure.New(failure.Conflict, "branch_does_not_fail",
		"This branch does not fail its checks any more.")
	failNothingToTell = failure.New(failure.Conflict, "nothing_to_tell",
		"The agent knows all that there is about this pull request.")
	failPullOfNoTask = failure.New(failure.NotFound, "pull_request_without_task",
		"No task works on this pull request.")
)

// ToldTask is the task whose agent was told.
//
//ts:export ToldTask
type ToldTask struct {
	Task shipping.TaskName `json:"task"`
	// Works is true when its agent is at work on it now. Otherwise the task waits
	// for room, or its agent reads the message with its next turn.
	Works bool `json:"works"`
}

// MendBranch has an agent repair the branch of the repository in folder because a person wants it, if
// its checks fail and nobody is at it. It reports whether there is a new task for it.
func (b *Board) MendBranch(ctx context.Context, place shipping.Place, folder string) (told ToldTask, made bool, refused *Refusal) {
	// Whoever asks a second time waits here and finds the task that was made first.
	b.telling.Lock()
	defer b.telling.Unlock()

	broken, fails := b.brokenBranch(ctx, place, folder, b.Store.ListTasks(ctx, true))
	switch known := broken.source.Known.Err; {
	case !fails && known != nil:
		return ToldTask{}, false, &Refusal{Failure: GitHubFailure(known), Cause: known}
	case !fails:
		return ToldTask{}, false, &Refusal{Failure: failBranchPasses}
	case broken.note.Repair != nil:
		return ToldTask{Task: *broken.note.Repair, Works: true}, false, nil
	}
	return b.repair(ctx, broken, store.FromPerson, store.TaskCreateOptions{CreatedBy: PersonIn(ctx)})
}

// A brokenBranch is a branch whose checks fail.
type brokenBranch struct {
	place   shipping.Place
	source  shipping.Source
	failure shipping.Failure
	note    *shipping.FailureNote
}

// brokenBranch reports whether the branch of the repository in folder fails, and
// which of the tasks can be the reason.
func (b *Board) brokenBranch(ctx context.Context, place shipping.Place, folder string, tasks []store.Task) (brokenBranch, bool) {
	broken := brokenBranch{place: place, source: b.ShippingOf(ctx, folder, b.Record().ShippingFor(folder))}
	broken.source.Name = filepath.Base(folder)
	var fails bool
	if broken.failure, fails = shipping.Failing(broken.source.Known.State.Commits); fails {
		broken.note = shipping.Build([]shipping.Source{broken.source}, WorkOfTasks(tasks)).Repositories[0].Failure
	}
	return broken, fails
}

// repair has an agent repair a branch. It reports whether there is a new task for
// it, which gets the owner in opts. The caller holds telling.
func (b *Board) repair(ctx context.Context, broken brokenBranch, by store.SenderKind, opts store.TaskCreateOptions) (told ToldTask, made bool, refused *Refusal) {
	letter, err := shipping.AboutFailure(ctx, b.github, broken.place.Repo, broken.source, broken.failure)
	if err != nil {
		return ToldTask{}, false, &Refusal{Failure: GitHubFailure(err), Cause: err}
	}
	if note := broken.note; len(note.Tasks) == 1 && !note.Others {
		works, err := b.send(ctx, note.Tasks[0].ID, letter, by)
		if err == nil {
			return ToldTask{Task: note.Tasks[0], Works: works}, false, nil
		}
		if !errors.Is(err, store.ErrTaskClosed) {
			return ToldTask{}, false, &Refusal{Failure: FailTaskNotSaved, Cause: err}
		}
	}
	opts.Title, opts.Prompt, opts.Told = "Repair the checks of "+broken.source.Branch, letter.Text, letter.News
	startedBy := store.TriggerUser
	if by != store.FromPerson {
		startedBy = store.TriggerAutoPromote
	}
	task, err := b.MakeTask(ctx, startedBy, work.Start, opts)
	if err != nil {
		return ToldTask{}, false, &Refusal{Failure: FailTaskNotSaved, Cause: err}
	}
	return ToldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status != store.TaskStatusBacklog}, true, nil
}

// send gives the agent of a task a letter. When a person has pressed for it, the
// message counts as theirs, and a task that failed goes on as well. Otherwise the letter
// waits there for the person, as it does when the agent was ended in the middle of its
// work, or has had its turns without them: a repair that fails has news of its own, and
// nothing else would end that. It reports whether the agent goes to work.
func (b *Board) send(ctx context.Context, id uuid.UUID, letter shipping.Letter, by store.SenderKind) (works bool, err error) {
	works, err = b.Work.Tell(ctx, id, work.Word{From: store.Sender{Kind: by}, Text: letter.Text, News: letter.News})
	if err != nil || works || by == store.FromPerson {
		return works, err
	}
	turns := b.Record().TurnsAlone()
	err = b.Work.GoOn(ctx, id, "", func(t *store.Task) bool {
		return t.Status == store.TaskStatusWaiting && !t.IsCutOff() && t.MayGoOnAlone(turns)
	})
	if work.IsRefusal(err) {
		return false, nil
	}
	return err == nil, err
}

// PullName names a pull request in a request.
type PullName struct {
	Folder string `json:"folder"`
	Number int    `json:"number"`
}

// TellAgent tells the agent of the task that works on a pull request what that needs, because a
// person wants it.
func (b *Board) TellAgent(ctx context.Context, place shipping.Place, name *PullName) (ToldTask, *Refusal) {
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.Store.ListTasks(ctx, false)
	pull, refused := b.FindPull(ctx, place, name.Number, pullsIn(tasks, name.Folder))
	if refused != nil {
		return ToldTask{}, refused
	}
	task, ok := TaskOfPull(tasks, name.Folder, pull)
	if !ok {
		return ToldTask{}, &Refusal{Failure: failPullOfNoTask}
	}
	return b.tellOf(ctx, place, pull, task, store.FromPerson)
}

// TaskOfPull returns the task whose work in folder a pull request brings to its branch.
func TaskOfPull(tasks []store.Task, folder string, pull github.Pull) (store.Task, bool) {
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return workIn(t, shipping.TaskName{}, folder).Has(pull) })
	if i < 0 {
		return store.Task{}, false
	}
	return tasks[i], true
}

// tellOf tells the agent of a task all that is new about its pull request. The
// caller holds telling.
func (b *Board) tellOf(ctx context.Context, place shipping.Place, pull github.Pull, task store.Task, by store.SenderKind) (ToldTask, *Refusal) {
	news := shipping.NewsOf(pull, task.Told)
	if len(news) == 0 {
		return ToldTask{}, &Refusal{Failure: failNothingToTell}
	}
	letter, err := shipping.AboutPull(ctx, b.github, place.Repo, pull, news)
	if err != nil {
		return ToldTask{}, &Refusal{Failure: GitHubFailure(err), Cause: err}
	}
	works, err := b.send(ctx, task.ID, letter, by)
	switch {
	case errors.Is(err, store.ErrTaskClosed):
		return ToldTask{}, &Refusal{Failure: failTaskReadsNothing}
	case err != nil:
		return ToldTask{}, &Refusal{Failure: FailTaskNotSaved, Cause: err}
	}
	return ToldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: works}, nil
}
