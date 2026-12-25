// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskListQuery = newFailure(http.StatusBadRequest, "task_list_query_invalid",
		"The list of tasks cannot be shown like this. Load it again from the start.")
	failTaskIDsMissing = newFailure(http.StatusBadRequest, "task_ids_missing",
		"No task was chosen. Choose at least one.")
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

// listArchived answers GET /api/tasks?archived=true. q searches the title, the
// prompt, the tags and the oversight.
func (h *Handler) listArchived(w http.ResponseWriter, r *http.Request, s *store.Store, query url.Values) {
	limit := defaultArchivePage
	if raw := query.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxArchivePage {
			failWith(w, r, failTaskListQuery, err, map[string]any{"field": "limit", "min": 1, "max": maxArchivePage})
			return
		}
		limit = n
	}
	page, err := s.ArchivedTasks(r.Context(), store.ArchiveQuery{
		Principal: principalFromRequest(r), Text: query.Get("q"), Before: query.Get("before"), Limit: limit,
	})
	if err != nil {
		failWith(w, r, failTaskListQuery, err, map[string]any{"field": "before"})
		return
	}
	httpjson.Write(w, http.StatusOK, taskPage(page))
}

// taskRecord is a task that is live, archived (archived is true) or deleted
// (deleted_at is set).
//
//ts:export TaskRecord
type taskRecord struct {
	store.Task
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	// PurgeAt is when a deleted task can no longer be restored. Its files go
	// when the workspace is next opened after that.
	PurgeAt *time.Time `json:"purge_at,omitempty"`
}

func (h *Handler) taskRecord(t store.TaskRecord) taskRecord {
	rec := taskRecord{Task: t.Task, DeletedAt: t.DeletedAt}
	if t.DeletedAt != nil {
		purge := t.DeletedAt.AddDate(0, 0, h.retentionDays)
		rec.PurgeAt = &purge
	}
	return rec
}

// SetTombstoneRetention tells the handler for how many days a deleted task is
// kept.
func (h *Handler) SetTombstoneRetention(days int) { h.retentionDays = days }

// GetTask answers GET /api/tasks/{id} with a task that is live, archived or
// deleted.
func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, ok := s.FindTask(r.Context(), principalFromRequest(r), id)
	if !ok {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	httpjson.Write(w, http.StatusOK, h.taskRecord(task))
}

// ListDeletedTasks returns the tasks that were deleted and can still be
// restored, the last deleted first.
func (h *Handler) ListDeletedTasks(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	deleted := s.DeletedTasks(r.Context(), principalFromRequest(r))
	out := make([]taskRecord, len(deleted))
	for i, t := range deleted {
		out[i] = h.taskRecord(t)
	}
	httpjson.Write(w, http.StatusOK, out)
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
func (h *Handler) ArchiveAllDone(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeOptionalBody[struct {
		IDs *[]uuid.UUID `json:"ids"`
	}](w, r)
	if !ok {
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	var tasks []store.Task
	if req.IDs != nil {
		tasks = findTasks(r, s, *req.IDs)
	} else {
		tasks = s.TasksForPrincipal(r.Context(), principalFromRequest(r), false)
	}
	done := make([]store.Task, 0, len(tasks))
	for _, t := range tasks {
		if !t.Archived && (t.Status == store.TaskStatusDone || t.Status == store.TaskStatusCancelled) {
			done = append(done, t)
		}
	}
	archived, err := h.archiveEach(r.Context(), s, done, true)
	if err != nil {
		failWith(w, r, failTaskNotSaved, err, map[string]any{"archived": archived})
		return
	}
	httpjson.Write(w, http.StatusOK, tasksArchived{archived})
}

// UnarchiveTasks takes the tasks with the given ids out of the archive. The
// answer names those that were in it.
func (h *Handler) UnarchiveTasks(w http.ResponseWriter, r *http.Request) {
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
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	var archived []store.Task
	for _, t := range findTasks(r, s, req.IDs) {
		if t.Archived {
			archived = append(archived, t)
		}
	}
	unarchived, err := h.archiveEach(r.Context(), s, archived, false)
	if err != nil {
		failWith(w, r, failTaskNotSaved, err, map[string]any{"unarchived": unarchived})
		return
	}
	httpjson.Write(w, http.StatusOK, tasksUnarchived{unarchived})
}

// findTasks returns those of the tasks that exist and the caller may see, each
// once.
func findTasks(r *http.Request, s *store.Store, ids []uuid.UUID) []store.Task {
	var tasks []store.Task
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		t, ok := s.FindTask(r.Context(), principalFromRequest(r), id)
		if ok && t.DeletedAt == nil && !seen[id] {
			seen[id] = true
			tasks = append(tasks, t.Task)
		}
	}
	return tasks
}

// archiveEach archives the tasks or takes them out of the archive, and returns
// the ids of those it did before one failed.
func (h *Handler) archiveEach(ctx context.Context, s *store.Store, tasks []store.Task, archived bool) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, t := range tasks {
		if err := h.applyArchive(ctx, s, t, archived); err != nil {
			return ids, err
		}
		ids = append(ids, t.ID)
	}
	return ids, nil
}
