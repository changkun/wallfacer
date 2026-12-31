// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// How an agent gets to know what became of its work on the host, when a person
// presses for it.

var (
	failBranchPasses = newFailure(http.StatusConflict, "branch_does_not_fail",
		"This branch does not fail its checks any more.")
	failNothingToTell = newFailure(http.StatusConflict, "nothing_to_tell",
		"The agent knows all that there is about this pull request.")
	failPullOfNoTask = newFailure(http.StatusNotFound, "pull_request_without_task",
		"No task works on this pull request.")
)

// toldTask is the task whose agent was told.
//
//ts:export ToldTask
type toldTask struct {
	Task shipping.TaskName `json:"task"`
	// Works is true when its agent is at work on it now. Otherwise the task waits
	// for room, or its agent reads the message with its next turn.
	Works bool `json:"works"`
}

// RepairBranch has an agent repair a branch whose checks fail. When only one task
// can be the reason, its agent goes on. Otherwise, or when nobody works on that
// one any more, there is a new task for it.
func (b *Board) RepairBranch(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
	}](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, made, refused := b.mend(r.Context(), place, req.Folder)
	switch {
	case refused != nil:
		refused.answer(w, r)
	case made:
		reply.JSON(w, http.StatusCreated, told)
	default:
		reply.JSON(w, http.StatusOK, told)
	}
}

// mend has an agent repair the branch of the repository in folder because a person wants it, if
// its checks fail and nobody is at it. It reports whether there is a new task for it.
func (b *Board) mend(ctx context.Context, place shipping.Place, folder string) (told toldTask, made bool, refused *refusal) {
	// Whoever asks a second time waits here and finds the task that was made first.
	b.telling.Lock()
	defer b.telling.Unlock()

	broken, fails := b.brokenBranch(ctx, place, folder, b.store.ListTasks(ctx, true))
	switch known := broken.source.Known.Err; {
	case !fails && known != nil:
		return toldTask{}, false, &refusal{failure: githubFailure(known), cause: known}
	case !fails:
		return toldTask{}, false, &refusal{failure: failBranchPasses}
	case broken.note.Repair != nil:
		return toldTask{Task: *broken.note.Repair, Works: true}, false, nil
	}
	return b.repair(ctx, broken, store.FromPerson, store.TaskCreateOptions{CreatedBy: personIn(ctx)})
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
	broken := brokenBranch{place: place, source: b.shippingOf(ctx, folder, b.record().ShippingFor(folder))}
	broken.source.Name = filepath.Base(folder)
	var fails bool
	if broken.failure, fails = shipping.Failing(broken.source.Known.State.Commits); fails {
		broken.note = shipping.Build([]shipping.Source{broken.source}, workOf(tasks)).Repositories[0].Failure
	}
	return broken, fails
}

// repair has an agent repair a branch. It reports whether there is a new task for
// it, which gets the owner in opts. The caller holds telling.
func (b *Board) repair(ctx context.Context, broken brokenBranch, by store.SenderKind, opts store.TaskCreateOptions) (told toldTask, made bool, refused *refusal) {
	letter, err := shipping.AboutFailure(ctx, b.github, broken.place.Repo, broken.source, broken.failure)
	if err != nil {
		return toldTask{}, false, &refusal{failure: githubFailure(err), cause: err}
	}
	if note := broken.note; len(note.Tasks) == 1 && !note.Others {
		works, err := b.send(ctx, note.Tasks[0].ID, letter, by)
		if err == nil {
			return toldTask{Task: note.Tasks[0], Works: works}, false, nil
		}
		if !errors.Is(err, store.ErrTaskClosed) {
			return toldTask{}, false, &refusal{failure: failTaskNotSaved, cause: err}
		}
	}
	opts.Title, opts.Prompt, opts.Told = "Repair the checks of "+broken.source.Branch, letter.Text, letter.News
	startedBy := store.TriggerUser
	if by != store.FromPerson {
		startedBy = store.TriggerAutoPromote
	}
	task, err := b.createOne(ctx, startedBy, work.Start, opts)
	if err != nil {
		return toldTask{}, false, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status != store.TaskStatusBacklog}, true, nil
}

// send gives the agent of a task a letter. When a person has pressed for it, the
// message counts as theirs, and a task that failed goes on as well. Otherwise the letter
// waits there for the person, as it does when the agent was ended in the middle of its
// work, or has had its turns without them: a repair that fails has news of its own, and
// nothing else would end that. It reports whether the agent goes to work.
func (b *Board) send(ctx context.Context, id uuid.UUID, letter shipping.Letter, by store.SenderKind) (works bool, err error) {
	works, err = b.work.Tell(ctx, id, work.Word{From: store.Sender{Kind: by}, Text: letter.Text, News: letter.News})
	if err != nil || works || by == store.FromPerson {
		return works, err
	}
	turns := b.record().TurnsAlone()
	err = b.work.GoOn(ctx, id, "", func(t *store.Task) bool {
		return t.Status == store.TaskStatusWaiting && !t.IsCutOff() && t.MayGoOnAlone(turns)
	})
	if work.IsRefusal(err) {
		return false, nil
	}
	return err == nil, err
}

// pullName names a pull request in a request.
type pullName struct {
	Folder string `json:"folder"`
	Number int    `json:"number"`
}

// TellOfPull tells the agent of a task what its pull request needs: checks that
// failed, a conflict, and what reviews ask for.
func (b *Board) TellOfPull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[pullName](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, refused := b.tellAgent(r.Context(), place, req)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, told)
}

// tellAgent tells the agent of the task that works on a pull request what that needs, because a
// person wants it.
func (b *Board) tellAgent(ctx context.Context, place shipping.Place, name *pullName) (toldTask, *refusal) {
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.store.ListTasks(ctx, false)
	pull, refused := b.findPull(ctx, place, name.Number, pullsIn(tasks, name.Folder))
	if refused != nil {
		return toldTask{}, refused
	}
	task, ok := taskOf(tasks, name.Folder, pull)
	if !ok {
		return toldTask{}, &refusal{failure: failPullOfNoTask}
	}
	return b.tellOf(ctx, place, pull, task, store.FromPerson)
}

// taskOf returns the task whose work in folder a pull request brings to its branch.
func taskOf(tasks []store.Task, folder string, pull github.Pull) (store.Task, bool) {
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return workIn(t, shipping.TaskName{}, folder).Has(pull) })
	if i < 0 {
		return store.Task{}, false
	}
	return tasks[i], true
}

// tellOf tells the agent of a task all that is new about its pull request. The
// caller holds telling.
func (b *Board) tellOf(ctx context.Context, place shipping.Place, pull github.Pull, task store.Task, by store.SenderKind) (toldTask, *refusal) {
	news := shipping.NewsOf(pull, task.Told)
	if len(news) == 0 {
		return toldTask{}, &refusal{failure: failNothingToTell}
	}
	letter, err := shipping.AboutPull(ctx, b.github, place.Repo, pull, news)
	if err != nil {
		return toldTask{}, &refusal{failure: githubFailure(err), cause: err}
	}
	works, err := b.send(ctx, task.ID, letter, by)
	switch {
	case errors.Is(err, store.ErrTaskClosed):
		return toldTask{}, &refusal{failure: failTaskReadsNothing}
	case err != nil:
		return toldTask{}, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: works}, nil
}
