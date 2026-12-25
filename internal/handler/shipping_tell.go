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

	source := b.shippingOf(r.Context(), req.Folder, b.record().ShippingFor(req.Folder))
	source.Name = filepath.Base(req.Folder)
	failure, fails := shipping.Failing(source.Known.State.Commits)
	if !fails {
		if source.Known.Err != nil {
			failGitHub(w, r, source.Known.Err)
			return
		}
		fail(w, r, failBranchPasses, nil)
		return
	}
	work := workOf(b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true))
	note := shipping.Build([]shipping.Source{source}, work).Repositories[0].Failure
	if note.Repair != nil {
		httpjson.Write(w, http.StatusOK, toldTask{Task: *note.Repair, Works: true})
		return
	}
	letter, err := shipping.AboutFailure(r.Context(), b.github, place.Repo, source, failure)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	if len(note.Tasks) == 1 && !note.Others {
		switch works, err := b.send(r.Context(), note.Tasks[0].ID, letter); {
		case err == nil:
			httpjson.Write(w, http.StatusOK, toldTask{Task: note.Tasks[0], Works: works})
			return
		case !errors.Is(err, store.ErrTaskClosed):
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}
	b.repairInNewTask(w, r, "Repair the checks of "+source.Branch, letter)
}

func (b *Board) repairInNewTask(w http.ResponseWriter, r *http.Request, title string, letter shipping.Letter) {
	opts := taskText{Prompt: letter.Text}.options(r)
	opts.Title, opts.Told = title, letter.News
	task, err := b.store.CreateTaskWithOptions(r.Context(), opts)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	b.afterCreate(r.Context(), b.store, task)
	// Without room the task stays in the backlog, where the person finds it.
	refused := b.startTask(r.Context(), b.store, task.ID)
	if refused != nil && refused.failure != failParallelLimit {
		refused.answer(w, r)
		return
	}
	httpjson.Write(w, http.StatusCreated, toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: refused == nil})
}

// send gives the agent of a task a letter that a person has pressed for, so the
// message counts as theirs. It reports whether the agent goes to work on it.
func (b *Board) send(ctx context.Context, id uuid.UUID, letter shipping.Letter) (works bool, err error) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	posted, err := b.post(ctx, b.store, id, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: letter.Text, News: letter.News})
	return posted.Starts, err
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
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return workIn(t, shipping.TaskName{}, req.Folder).Has(pull) })
	if i < 0 {
		fail(w, r, failPullOfNoTask, nil)
		return
	}
	task := tasks[i]
	news := shipping.NewsOf(pull, task.Told)
	if len(news) == 0 {
		fail(w, r, failNothingToTell, nil)
		return
	}
	letter, err := shipping.AboutPull(r.Context(), b.github, place.Repo, pull, news)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	switch works, err := b.send(r.Context(), task.ID, letter); {
	case errors.Is(err, store.ErrTaskClosed):
		fail(w, r, failTaskReadsNothing, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		httpjson.Write(w, http.StatusOK, toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: works})
	}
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
