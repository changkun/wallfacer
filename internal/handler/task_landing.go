// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotLanding = failure.New(failure.Conflict, "task_not_in_line",
		"This task is no longer in the queue.")
	failTaskPublished = failure.New(failure.Conflict, "task_being_published",
		"This task is already being merged and cannot be removed from the queue.")
	failGitInTheWay = failure.New(failure.Conflict, "git_changes_in_the_way",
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
		if task, err := b.Store.GetTask(r.Context(), id); err == nil && task.Landing != nil && task.Landing.Stop != nil {
			stopped = *task.Landing
			req.Message = cmp.Or(req.Message, stopped.Message)
			req.LookedAt = append(req.LookedAt, stopped.LookedAt...)
		}
	}
	task, refused := b.MayAccept(r.Context(), id, req.LookedAt, req.Anyway)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	inPull := stopped.InPull
	if req.PullRequest {
		if inPull = b.FoldersOnGitHub(task); len(inPull) == 0 {
			fail(w, r, failTaskNotOnGitHub, nil)
			return
		}
	}
	accepted := store.Acceptance{By: store.TriggerUser, Message: strings.TrimSpace(req.Message), LookedAt: req.LookedAt, InPull: inPull}
	if stopped.Stop != nil {
		accepted.Commit = stopped.Stop.Uncommitted
	}
	err := b.Work.Accept(r.Context(), task, accepted)
	if refused := core.WorkRefusal(err, core.FailTaskNotWaiting); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
}

// TakeOutTask takes accepted work out of the line. The task waits for its person
// again, who can say something to the agent or accept the work once more.
func (b *Board) TakeOutTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	switch err := b.Runner.TakeOut(r.Context(), id); {
	case errors.Is(err, store.ErrTaskNotFound):
		fail(w, r, core.FailTaskNotFound, nil)
	case errors.Is(err, store.ErrNotLanding):
		fail(w, r, failTaskNotLanding, nil)
	case errors.Is(err, store.ErrPublished):
		fail(w, r, failTaskPublished, nil)
	case err != nil:
		fail(w, r, core.FailTaskNotSaved, err)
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
		if q := b.Runner.Question(r.Context(), folder); q != nil {
			answer.Questions = append(answer.Questions, lineQuestion{
				Folder: folder, Branch: q.Branch, Here: q.Here, Remote: q.Remote, NoAnswer: q.NoAnswer,
			})
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}
