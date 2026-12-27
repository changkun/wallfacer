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
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"
)

var failSearchTooShort = newFailure(http.StatusBadRequest, "task_search_too_short",
	"Type at least two characters to search the tasks.")

// SearchTasks answers GET …/tasks/search with the tasks that q asks for:
// #tag and #"two words" name tags, and every other word has to be in the title,
// the prompt, the tags or the oversight, or begin the id.
func (b *Board) SearchTasks(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		fail(w, r, failSearchTooShort, nil)
		return
	}
	s := b.store
	results, err := s.SearchTasks(r.Context(), principalFromRequest(r), q)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	httpjson.Write(w, http.StatusOK, results)
}

// ListSummaries returns the immutable summaries of the completed tasks.
// Unlike ListTasks, it reads summary.json files directly without loading the
// full task.json, making it efficient for cost dashboards and analytics.
// Tasks that completed before summary.json was introduced are omitted.
func (b *Board) ListSummaries(w http.ResponseWriter, r *http.Request) {
	s := b.store
	summaries, err := s.ListSummaries(r.Context(), principalFromRequest(r))
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	if summaries == nil {
		summaries = []store.TaskSummary{}
	}
	httpjson.Write(w, http.StatusOK, summaries)
}

// ListTasks answers GET …/tasks: the live tasks, in the order of the board.
// With archived=true it answers a page of the archived tasks instead; before,
// limit and q belong to that list. include_archived=true adds all archived tasks
// to the live ones. ?chat= lists those that were proposed in a chat, whatever became of them.
func (b *Board) ListTasks(w http.ResponseWriter, r *http.Request) {
	s := b.store
	query := r.URL.Query()
	if query.Get("archived") == "true" {
		b.listArchived(w, r, s, query)
		return
	}
	if chat := query.Get("chat"); chat != "" {
		httpjson.Write(w, http.StatusOK, append([]store.Task{}, b.tasksOfChat(r.Context(), chat)...))
		return
	}
	for _, field := range []string{"before", "limit", "q", "project"} {
		if query.Has(field) {
			failWith(w, r, failTaskListQuery, nil, map[string]any{"field": field})
			return
		}
	}
	includeArchived := query.Get("include_archived") == "true"
	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), includeArchived)
	if tasks == nil {
		tasks = []store.Task{}
	}
	if q := r.URL.Query().Get("failure_category"); q != "" {
		category, ok2 := store.ParseFailureCategory(q)
		if !ok2 {
			fail(w, r, failTaskFailureCategory, nil)
			return
		}
		tasks = filterByFailureCategory(tasks, category)
	}
	httpjson.Write(w, http.StatusOK, tasks)
}

// filterByFailureCategory returns only those tasks whose FailureCategory
// matches cat. The input slice is not modified; a new slice is returned.
func filterByFailureCategory(tasks []store.Task, cat store.FailureCategory) []store.Task {
	filtered := make([]store.Task, 0, len(tasks))
	for _, t := range tasks {
		if t.FailureCategory == cat {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// CreateTask creates a new task in backlog status, with everything the request
// asks for or, when some of it cannot be used, not at all. For a proposal of a chat that is a
// task already it answers with that one.
func (b *Board) CreateTask(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Title string `json:"title"` // empty: one is made from the prompt
		taskText
		taskSettings
		About    *store.About      `json:"about"`     // what the task is for, or null
		FromChat *store.ChatOrigin `json:"from_chat"` // where it was proposed, or null
	}](w, r)
	if !ok {
		return
	}
	if refused := cmp.Or(b.checkText(req.taskText), b.checkSettings(req.taskSettings), checkAbout(req.About), b.checkFromChat(r, req.FromChat)); refused != nil {
		refused.answer(w, r)
		return
	}
	s := b.store
	if refused := checkDependencies(r.Context(), s, uuid.Nil, req.DependsOn); refused != nil {
		refused.answer(w, r)
		return
	}
	files, refused := b.chosenFiles(req.Files, "", nil)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	opts := req.options(r)
	req.apply(&opts)
	opts.Title, opts.Files, opts.About, opts.FromChat = strings.TrimSpace(req.Title), files, req.About, req.FromChat
	if from := req.FromChat; from != nil {
		opts.Project = b.projectAfter(b.projectOfChat(r.Context(), from.Chat))
	}
	task, created, err := b.createOnce(r.Context(), opts)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	if !created {
		httpjson.Write(w, http.StatusOK, task)
		return
	}
	b.afterCreate(r.Context(), s, task)
	httpjson.Write(w, http.StatusCreated, task)
}

// afterCreate records that a person created the task and has it named, unless they
// named it themselves.
func (h *Handler) afterCreate(ctx context.Context, s *store.Store, task *store.Task) {
	h.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData("", store.TaskStatusBacklog, store.TriggerUser, nil))
	if task.Title == "" {
		h.runner.GenerateTitleBackground(task.ID, task.Prompt)
	}
}

var (
	failTaskFailureCategory = newFailure(http.StatusBadRequest, "task_failure_category_unknown",
		"There is no such kind of failure to show the tasks of.")
	failTaskCommitting = newFailure(http.StatusConflict, "task_committing",
		"The changes of the task are being committed. Delete it when that is done.")
)

// DeleteTask puts a task in the trash, where it stays until it is purged. Its
// agent is stopped, and its working copy does not go into the trash.
func (b *Board) DeleteTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Reason string `json:"reason"`
	}](w, r)
	if !ok {
		return
	}
	if _, err := b.store.GetTask(r.Context(), id); err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	switch err := b.deleteTask(r.Context(), id, req.Reason); {
	case errors.Is(err, errCommitting):
		fail(w, r, failTaskCommitting, nil)
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// deleteTask puts a task in the trash, and ends what there is of it besides.
func (b *Board) deleteTask(ctx context.Context, id uuid.UUID, reason string) error {
	task, err := b.moveToTrash(ctx, b.store, id, reason)
	if task != nil && task.Status == store.TaskStatusInProgress {
		b.runner.StopAgents(id) // also when only the cancellation was stored
	}
	if err != nil {
		return err
	}
	if len(task.WorktreePaths) > 0 {
		b.runner.CleanupWorktrees(id, task.WorktreePaths, task.BranchName)
	}
	b.cascadeArchiveThreadsForTask(id.String())
	return nil
}

// errCommitting refuses to delete a task whose working copy is in use.
var errCommitting = errors.New("the task is being committed")

// moveToTrash stores that the task is deleted and answers how it was. A running
// one is cancelled as well, because nothing works on it when it is restored. It
// holds promoteMu, so that no automation starts or submits the task meanwhile.
func (h *Handler) moveToTrash(ctx context.Context, s *store.Store, id uuid.UUID, reason string) (*store.Task, error) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	switch task.Status {
	case store.TaskStatusCommitting:
		return nil, errCommitting
	case store.TaskStatusInProgress:
		if err := s.CancelTask(ctx, id); err != nil {
			return nil, err
		}
		h.insertEventOrLog(ctx, s, id, store.EventTypeStateChange,
			store.NewStateChangeData(task.Status, store.TaskStatusCancelled, store.TriggerUser, nil))
	}
	return task, s.DeleteTask(ctx, id, reason)
}
