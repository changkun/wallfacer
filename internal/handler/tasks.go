// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failSearchTooShort = newFailure(http.StatusBadRequest, "task_search_too_short",
	"Enter at least two characters.")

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
	reply.JSON(w, http.StatusOK, results)
}

// ListSummaries returns the immutable summaries of the completed tasks.
// Unlike ListTasks, it reads summary.json files directly without loading the
// full task.json, making it efficient for cost dashboards and analytics.
// Tasks without one are omitted.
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
	reply.JSON(w, http.StatusOK, summaries)
}

// ListTasks answers GET …/tasks: the live tasks, in the order of the board.
// include_archived=true adds all archived tasks to them. ?chat= lists those that were
// proposed in a chat, whatever became of them.
func (b *Board) ListTasks(w http.ResponseWriter, r *http.Request) {
	s := b.store
	query := r.URL.Query()
	if chat := query.Get("chat"); chat != "" {
		reply.JSON(w, http.StatusOK, append([]store.Task{}, b.tasksOfChat(r.Context(), chat)...))
		return
	}
	for _, field := range []string{"archived", "before", "limit", "q", "project"} {
		if query.Has(field) {
			failWith(w, r, failTaskListQuery, nil, map[string]any{"field": field})
			return
		}
	}
	includeArchived := query.Get("include_archived") == "true"
	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), includeArchived)
	if q := r.URL.Query().Get("failure_category"); q != "" {
		category, ok2 := store.ParseFailureCategory(q)
		if !ok2 {
			fail(w, r, failTaskFailureCategory, nil)
			return
		}
		tasks = filterByFailureCategory(tasks, category)
	}
	reply.JSON(w, http.StatusOK, tasks)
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

// CreateTask creates a new task, with everything the request asks for or, when some of it
// cannot be used, not at all. With start an agent begins with it, or it is queued while there is
// no room for one more. For a proposal of a chat that is a task already it answers with that one.
func (b *Board) CreateTask(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Title string `json:"title,omitzero"` // empty: one is made from the prompt
		taskText
		taskSettings
		About    *store.About      `json:"about,omitzero"`     // what the task is for, or null
		FromChat *store.ChatOrigin `json:"from_chat,omitzero"` // where it was proposed, or null
		Start    bool              `json:"start,omitzero"`     // now, or when there is room for one more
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
	task, created, err := b.createOnce(r.Context(), whenMade(req.Start), opts)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	if !created {
		reply.JSON(w, http.StatusOK, task)
		return
	}
	reply.JSON(w, http.StatusCreated, task)
}

var (
	failTaskFailureCategory = newFailure(http.StatusBadRequest, "task_failure_category_unknown",
		"This failure category does not exist.")
	failTaskCommitting = newFailure(http.StatusConflict, "task_committing",
		"This task is being merged. Delete it when that is done.")
)

// DeleteTask puts a task in the trash, where it stays until it is purged. Its
// agent is stopped, and its working copy does not go into the trash.
func (b *Board) DeleteTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Reason string `json:"reason,omitzero"`
	}](w, r)
	if !ok {
		return
	}
	if refused := workRefusal(b.work.Discard(r.Context(), id, req.Reason), failTaskCommitting); refused != nil {
		refused.answer(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
