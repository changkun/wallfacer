// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotLanding = newFailure(http.StatusConflict, "task_not_in_line",
		"This task is no longer in the queue.")
	failTaskPublished = newFailure(http.StatusConflict, "task_being_published",
		"This task is already being merged and cannot be removed from the queue.")
	failGitInTheWay = newFailure(http.StatusConflict, "git_changes_in_the_way",
		"This folder has uncommitted changes. Commit or stash them first.")
)

// CompleteTask accepts the work of a waiting task, with the commit message of the
// person when they send one. The work lands in the background when it is its turn.
func (b *Board) CompleteTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Message  string      `json:"message,omitzero"`
		LookedAt []look.File `json:"looked_at"` // as an earlier answer or ListTasksToLookAt had them
		// Anyway are the reasons to land although a rule is against it.
		Anyway []rules.Excuse `json:"anyway"`
		// PullRequest has the work go into a pull request, whatever the workspace has chosen.
		PullRequest bool `json:"pull_request"`
		// CommitChanges has the person's own changes committed first that kept the work from
		// being merged, the files that the task has named.
		CommitChanges bool `json:"commit_changes"`
	}](w, r)
	if !ok {
		return
	}
	var stopped store.Landing // what the person goes on with
	if req.CommitChanges {
		if task, err := b.store.GetTask(r.Context(), id); err == nil && task.Landing != nil && task.Landing.Stop != nil {
			stopped = *task.Landing
			req.Message = cmp.Or(req.Message, stopped.Message)
			req.LookedAt = append(req.LookedAt, stopped.LookedAt...)
		}
	}
	task, refused := b.mayAccept(r.Context(), id, req.LookedAt, req.Anyway)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	inPull := stopped.InPull
	if req.PullRequest {
		if inPull = b.foldersOnGitHub(task); len(inPull) == 0 {
			fail(w, r, failTaskNotOnGitHub, nil)
			return
		}
	}
	accepted := store.Acceptance{By: store.TriggerUser, Message: strings.TrimSpace(req.Message), LookedAt: req.LookedAt, InPull: inPull}
	if stopped.Stop != nil {
		accepted.Commit = stopped.Stop.Uncommitted
	}
	err := b.work.Accept(r.Context(), task, accepted)
	if refused := workRefusal(err, failTaskNotWaiting); refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
}

// mayAccept reports whether a person can accept the work of a task: agents have not failed to
// look at it when a rule asks for that and there is no excuse, and the person has looked at all
// changes that need it. It returns the task as they accept it, or what is missing when they
// cannot. The landing asks the same of what it puts on the branch, so what changes from here
// on is not missed.
func (b *Board) mayAccept(ctx context.Context, id uuid.UUID, seen []look.File, anyway []rules.Excuse) (*store.Task, *refusal) {
	task, refused := b.excused(ctx, id, anyway)
	if refused != nil {
		return nil, refused
	}
	// Work that nobody has reviewed is reviewed before it lands. When that was not possible, it
	// waits for a new review or an excuse.
	if last, ran := task.Reviewed(); ran && last.Outcome == hooks.Impossible && b.lacksReview(task, true) {
		return nil, b.against(failRuleReview, rules.RuleReview, b.ruleFor(task).Allows(rules.RuleReview), task.Folders(b.Folders())...)
	}
	files, err := b.runner.ToLookAt(ctx, task)
	if err != nil {
		return nil, &refusal{failure: failTaskDiff, cause: err}
	}
	if missing := look.Missing(files, seen); len(missing) > 0 {
		return nil, &refusal{failure: failLookFirst, details: map[string]any{"files": missing}}
	}
	return task, nil
}

// excused returns a waiting task with an exception from each rule that a person has an
// excuse for.
func (b *Board) excused(ctx context.Context, id uuid.UUID, anyway []rules.Excuse) (*store.Task, *refusal) {
	task, err := b.store.GetTask(ctx, id)
	if err != nil {
		return nil, &refusal{failure: failTaskNotFound}
	}
	if task.Status != store.TaskStatusWaiting {
		return nil, &refusal{failure: failTaskNotWaiting}
	}
	return b.except(ctx, task, anyway)
}

// TakeOutTask takes accepted work out of the line. The task waits for its person
// again, who can say something to the agent or accept the work once more.
func (b *Board) TakeOutTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	switch err := b.runner.TakeOut(r.Context(), id); {
	case errors.Is(err, store.ErrTaskNotFound):
		fail(w, r, failTaskNotFound, nil)
	case errors.Is(err, store.ErrNotLanding):
		fail(w, r, failTaskNotLanding, nil)
	case errors.Is(err, store.ErrPublished):
		fail(w, r, failTaskPublished, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
	}
}

// lineQuestion is why no work lands in a folder of the workspace at present: the
// branch has commits on both sides, or the remote does not answer.
//
//ts:export LineQuestion
type lineQuestion struct {
	Folder string `json:"folder"`
	Branch string `json:"branch"`
	// Here and Remote count the commits that only one side has.
	Here   int `json:"here"`
	Remote int `json:"remote"`
	// NoAnswer is what git said when the remote did not answer.
	NoAnswer string `json:"no_answer,omitempty"`
}

// lineQuestions has one entry for each folder in which no work lands.
//
//ts:export LineQuestions
type lineQuestions struct {
	Questions []lineQuestion `json:"questions"`
}

// GetLineQuestions answers with the repositories whose line stands still.
func (b *Board) GetLineQuestions(w http.ResponseWriter, r *http.Request) {
	answer := lineQuestions{Questions: []lineQuestion{}}
	for _, folder := range b.Folders() {
		if q := b.runner.Question(r.Context(), folder); q != nil {
			answer.Questions = append(answer.Questions, lineQuestion{
				Folder: folder, Branch: q.Branch, Here: q.Here, Remote: q.Remote, NoAnswer: q.NoAnswer,
			})
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// SettleLineQuestion has work land in a repository again: the commits that only
// this computer has go on top of those of the remote, or the remote is asked once
// more.
func (b *Board) SettleLineQuestion(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
	}](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Folder) {
		return
	}
	err := b.runner.Settle(r.Context(), req.Folder)
	if conflict, ok := errors.AsType[*gitbranch.Conflict](err); ok {
		failWith(w, r, failGitConflict, nil, map[string]any{"files": conflict.Files})
		return
	}
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); ok {
		f := failGitInTheWay
		if blocked.Busy {
			f = failGitUnfinished
		}
		failWith(w, r, f, nil, map[string]any{"files": blocked.Files})
		return
	}
	if err != nil {
		fail(w, r, failGitRebase, err)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
}
