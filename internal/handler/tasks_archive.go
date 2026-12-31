// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskListQuery = failure.New(failure.Invalid, "task_list_query_invalid",
		"The list of tasks could not be loaded. Reload the page.")
	failTaskIDsMissing = failure.New(failure.Invalid, "task_ids_missing",
		"Choose at least one task.")
)

const (
	defaultArchivePage = 50
	maxArchivePage     = 200
)

// taskPage is a part of the archived tasks, the last changed first. Archiving a
// task changes it, so the last archived one is first unless another changed
// since.
//
//ts:export TaskPage
type taskPage struct {
	Tasks []store.Task `json:"tasks"`
	Next  string       `json:"next"`  // send as before for the next page; empty on the last
	Total int          `json:"total"` // number of archived tasks that match, on all pages
}

// ListArchivedTasks answers GET …/tasks/archived. q is read as in
// SearchTasks, project names one as an address does, and status is that of the tasks.
func (b *Board) ListArchivedTasks(w http.ResponseWriter, r *http.Request) {
	s, query := b.Store, r.URL.Query()
	limit := defaultArchivePage
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxArchivePage {
			failWith(w, r, failTaskListQuery, err, map[string]any{"field": "limit", "min": 1, "max": maxArchivePage})
			return
		}
		limit = n
	}
	var of *string
	if query.Has("project") {
		of = new(projectInURL(query.Get("project")))
	}
	page, err := s.ArchivedTasks(r.Context(), store.ArchiveQuery{
		Project: of, Status: store.TaskStatus(query.Get("status")), Text: query.Get("q"), Before: query.Get("before"), Limit: limit,
	})
	if err != nil {
		failWith(w, r, failTaskListQuery, err, map[string]any{"field": "before"})
		return
	}
	reply.JSON(w, http.StatusOK, taskPage(page))
}

// GetTask answers GET …/tasks/{id} with a task that is live, archived or
// deleted.
func (b *Board) GetTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.Store
	task, ok := s.FindTask(r.Context(), id)
	if !ok {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, b.TaskRecord(task))
}

// ListDeletedTasks returns the tasks that were deleted and can still be
// restored, the last deleted first.
func (b *Board) ListDeletedTasks(w http.ResponseWriter, r *http.Request) {
	s := b.Store
	deleted := s.DeletedTasks(r.Context())
	out := make([]core.TaskRecord, len(deleted))
	for i, t := range deleted {
		out[i] = b.TaskRecord(t)
	}
	reply.JSON(w, http.StatusOK, out)
}

// tasksArchived names the tasks that a request has archived.
//
//ts:export TasksArchived
type tasksArchived struct {
	Archived []uuid.UUID `json:"archived"`
}

// tasksUnarchived names the tasks that a request has taken out of the archive.
//
//ts:export TasksUnarchived
type tasksUnarchived struct {
	Unarchived []uuid.UUID `json:"unarchived"`
}

// ArchiveAllDone archives the finished tasks with the given ids or, without
// ids, all of them. The answer names those it archived: one that is not
// finished, was archived before or does not exist is not among them.
func (b *Board) ArchiveAllDone(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeOptionalBody[struct {
		IDs *[]uuid.UUID `json:"ids"`
	}](w, r)
	if !ok {
		return
	}
	s := b.Store
	var tasks []store.Task
	if req.IDs != nil {
		tasks = findTasks(r, s, *req.IDs)
	} else {
		tasks = s.ListTasks(r.Context(), false)
	}
	done := make([]store.Task, 0, len(tasks))
	for _, t := range tasks {
		if !t.Archived && t.Status.IsFinished() {
			done = append(done, t)
		}
	}
	archived, err := b.ArchiveEach(r.Context(), s, done, true)
	if err != nil {
		failWith(w, r, core.FailTaskNotSaved, err, map[string]any{"archived": archived})
		return
	}
	reply.JSON(w, http.StatusOK, tasksArchived{archived})
}

// UnarchiveTasks takes the tasks with the given ids out of the archive. The
// answer names those that were in it.
func (b *Board) UnarchiveTasks(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		IDs []uuid.UUID `json:"ids"`
	}](w, r)
	if !ok {
		return
	}
	if len(req.IDs) == 0 {
		fail(w, r, failTaskIDsMissing, nil)
		return
	}
	s := b.Store
	var archived []store.Task
	for _, t := range findTasks(r, s, req.IDs) {
		if t.Archived {
			archived = append(archived, t)
		}
	}
	unarchived, err := b.ArchiveEach(r.Context(), s, archived, false)
	if err != nil {
		failWith(w, r, core.FailTaskNotSaved, err, map[string]any{"unarchived": unarchived})
		return
	}
	reply.JSON(w, http.StatusOK, tasksUnarchived{unarchived})
}

// findTasks returns those of the tasks that exist, each once.
func findTasks(r *http.Request, s *store.Store, ids []uuid.UUID) []store.Task {
	var tasks []store.Task
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		t, ok := s.FindTask(r.Context(), id)
		if ok && t.DeletedAt == nil && !seen[id] {
			seen[id] = true
			tasks = append(tasks, t.Task)
		}
	}
	return tasks
}
