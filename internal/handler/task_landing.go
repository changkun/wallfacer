// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotLanding = newFailure(http.StatusConflict, "task_not_in_line",
		"The task is not in the line any more. Look at its present state.")
	failTaskPublished = newFailure(http.StatusConflict, "task_being_published",
		"It is too late to take this task out: its work is on its way.")
	failGitInTheWay = newFailure(http.StatusConflict, "git_changes_in_the_way",
		"Uncommitted changes in this folder are in the way, so nothing was changed. Commit them or put them aside first.")
)

// CompleteTask accepts the work of a waiting task, with the commit message of the
// person when they send one. The work lands in the background when it is its turn.
func (b *Board) CompleteTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Message string `json:"message"`
	}](w, r)
	if !ok {
		return
	}
	// The automatic submit changes a waiting task under the same lock.
	promoteMu.Lock()
	defer promoteMu.Unlock()
	switch err := b.accept(r.Context(), b.store, id, strings.TrimSpace(req.Message), store.TriggerUser); {
	case errors.Is(err, store.ErrTaskNotFound):
		fail(w, r, failTaskNotFound, nil)
	case errors.Is(err, store.ErrNotWaiting):
		fail(w, r, failTaskNotWaiting, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "ok"})
	}
}

// accept puts the work of a waiting task in the line. The caller holds promoteMu.
func (h *Handler) accept(ctx context.Context, s *store.Store, id uuid.UUID, message string, trigger store.Trigger) error {
	if err := s.Accept(ctx, id, message, trigger); err != nil {
		return err
	}
	h.runner.Land(id)
	return nil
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
		httpjson.Write(w, http.StatusOK, statusAnswer{Status: "ok"})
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
	httpjson.Write(w, http.StatusOK, answer)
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
	httpjson.Write(w, http.StatusOK, statusAnswer{Status: "ok"})
}
