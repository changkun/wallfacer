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
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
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
	// A second press waits here and finds the task that the first one made.
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true)
	broken, fails := b.brokenBranch(r.Context(), place, req.Folder, tasks)
	switch {
	case !fails && broken.source.Known.Err != nil:
		failGitHub(w, r, broken.source.Known.Err)
		return
	case !fails:
		fail(w, r, failBranchPasses, nil)
		return
	case broken.note.Repair != nil:
		httpjson.Write(w, http.StatusOK, toldTask{Task: *broken.note.Repair, Works: true})
		return
	}
	var owner store.TaskCreateOptions
	setOwner(r, &owner)
	told, made, refused := b.repair(r.Context(), broken, store.FromPerson, owner)
	switch {
	case refused != nil:
		refused.answer(w, r)
	case made:
		httpjson.Write(w, http.StatusCreated, told)
	default:
		httpjson.Write(w, http.StatusOK, told)
	}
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
	task, err := b.store.CreateTaskWithOptions(ctx, opts)
	if err != nil {
		return toldTask{}, false, &refusal{failure: failTaskNotSaved, cause: err}
	}
	b.afterCreate(ctx, b.store, task)
	// Without room the task stays in the backlog, where the person finds it.
	refused = b.startTask(ctx, b.store, task.ID)
	if refused != nil && refused.failure != failParallelLimit {
		return toldTask{}, false, refused
	}
	return toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: refused == nil}, true, nil
}

// send gives the agent of a task a letter. When a person has pressed for it, the
// message counts as theirs, and a task that failed goes on as well. Otherwise the
// letter waits there for the person. It reports whether the agent goes to work.
func (b *Board) send(ctx context.Context, id uuid.UUID, letter shipping.Letter, by store.SenderKind) (works bool, err error) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	posted, err := b.post(ctx, b.store, id, store.Message{From: store.Sender{Kind: by}, Text: letter.Text, News: letter.News})
	if err != nil || posted.Starts || by == store.FromPerson {
		return posted.Starts, err
	}
	works, err = b.store.Wake(ctx, id, func(t *store.Task) bool {
		return t.Status == store.TaskStatusWaiting && !t.CostSpent() && !t.TokensSpent()
	})
	if works {
		b.diffCache.invalidate(id)
		b.runner.RunBackground(id)
	}
	return works, err
}

// TellOfPull tells the agent of a task what its pull request needs: checks that
// failed, a conflict, and what reviews ask for.
func (b *Board) TellOfPull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
		Number int    `json:"number"`
	}](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), false)
	known := b.shipped.Get(r.Context(), place, "", pullsIn(tasks, req.Folder), shippingAge)
	pull, open := openPull(known.State, req.Number)
	if !open {
		if known.Err != nil {
			failGitHub(w, r, known.Err)
			return
		}
		fail(w, r, failPullGone, nil)
		return
	}
	task, ok := taskOf(tasks, req.Folder, pull)
	if !ok {
		fail(w, r, failPullOfNoTask, nil)
		return
	}
	told, refused := b.tellOf(r.Context(), place, pull, task, store.FromPerson)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	httpjson.Write(w, http.StatusOK, told)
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

// pullsIn returns the IDs of the pull requests that bring the work of tasks from
// folder to its branch.
func pullsIn(tasks []store.Task, folder string) []string {
	var ids []string
	for _, t := range tasks {
		if id := t.Pulls[folder].ID; id != "" && t.CommitHashes[folder] == "" && t.Status != store.TaskStatusCancelled {
			ids = append(ids, id)
		}
	}
	return ids
}

// rememberPulls stores on each task the pull request that somebody opened for its
// branch, so that the next question to the host is about its reviews as well.
func (b *Board) rememberPulls(ctx context.Context, sources []shipping.Source, tasks []store.Task) {
	for _, s := range sources {
		for _, t := range tasks {
			if _, stored := t.Pulls[s.Folder]; stored || t.BranchName == "" {
				continue
			}
			work := workIn(t, shipping.TaskName{}, s.Folder)
			i := slices.IndexFunc(s.Known.State.Pulls, work.Has)
			if i < 0 {
				continue
			}
			p := s.Known.State.Pulls[i]
			if err := b.store.SetPull(ctx, t.ID, s.Folder, store.PullRef{ID: p.ID, Number: p.Number, URL: p.URL}); err != nil {
				logger.Handler.WarnContext(ctx, "the pull request of a task is not stored, and is looked up again", "task", t.ID, "error", err)
			}
		}
	}
}
