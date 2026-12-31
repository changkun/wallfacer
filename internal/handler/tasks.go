// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failSearchTooShort = failure.New(failure.Invalid, "task_search_too_short",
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
	s := b.Store
	results, err := s.SearchTasks(r.Context(), q)
	if err != nil {
		fail(w, r, failure.Internal, err)
		return
	}
	reply.JSON(w, http.StatusOK, results)
}

// ListSummaries returns the immutable summaries of the completed tasks.
// Unlike ListTasks, it reads summary.json files directly without loading the
// full task.json, making it efficient for cost dashboards and analytics.
// Tasks without one are omitted.
func (b *Board) ListSummaries(w http.ResponseWriter, r *http.Request) {
	s := b.Store
	summaries, err := s.ListSummaries(r.Context())
	if err != nil {
		fail(w, r, failure.Internal, err)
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
	s := b.Store
	query := r.URL.Query()
	if chat := query.Get("chat"); chat != "" {
		reply.JSON(w, http.StatusOK, append([]store.Task{}, b.TasksOfChat(r.Context(), chat)...))
		return
	}
	for _, field := range []string{"archived", "before", "limit", "q", "project"} {
		if query.Has(field) {
			failWith(w, r, failTaskListQuery, nil, map[string]any{"field": field})
			return
		}
	}
	includeArchived := query.Get("include_archived") == "true"
	tasks := s.ListTasks(r.Context(), includeArchived)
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
// no room for one more.
func (b *Board) CreateTask(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Title string `json:"title,omitzero"` // empty: one is made from the prompt
		core.TaskText
		core.TaskSettings
		About *store.About `json:"about,omitzero"` // what the task is for, or null
		Start bool         `json:"start,omitzero"` // now, or when there is room for one more
	}](w, r)
	if !ok {
		return
	}
	if refused := cmp.Or(b.CheckText(req.TaskText), b.CheckSettings(req.TaskSettings), core.CheckAbout(req.About)); refused != nil {
		refuse(w, r, refused)
		return
	}
	s := b.Store
	if refused := core.CheckDependencies(r.Context(), s, uuid.Nil, req.DependsOn); refused != nil {
		refuse(w, r, refused)
		return
	}
	files, refused := b.ChosenFiles(req.Files, "", nil)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	opts := req.Options(r.Context())
	req.Apply(&opts)
	opts.Title, opts.Files, opts.About = strings.TrimSpace(req.Title), files, req.About
	task, err := b.MakeTask(r.Context(), store.TriggerUser, core.WhenMade(req.Start), opts)
	if err != nil {
		fail(w, r, core.FailTaskNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusCreated, task)
}

var (
	failTaskFailureCategory = failure.New(failure.Invalid, "task_failure_category_unknown",
		"This failure category does not exist.")
	failTaskCommitting = failure.New(failure.Conflict, "task_committing",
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
	if refused := core.WorkRefusal(b.Work.Discard(r.Context(), id, req.Reason), failTaskCommitting); refused != nil {
		refuse(w, r, refused)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
