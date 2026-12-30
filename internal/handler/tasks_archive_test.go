// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// taskEntry is a task as the answers hold it.
type taskEntry struct {
	ID        uuid.UUID  `json:"id"`
	Prompt    string     `json:"prompt"`
	Position  int        `json:"position"`
	Archived  bool       `json:"archived"`
	DeletedAt *time.Time `json:"deleted_at"`
	PurgeAt   *time.Time `json:"purge_at"`
}

type archivePage struct {
	Tasks []taskEntry `json:"tasks"`
	Next  string      `json:"next"`
	Total int         `json:"total"`
}

func (a *api) archive(t *testing.T, query string) archivePage {
	t.Helper()
	rec := a.do(http.MethodGet, "/tasks/archived"+query, "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[archivePage](t, rec)
}

// seedArchived creates archived tasks, each archived after the one before.
func (a *api) seedArchived(t *testing.T, prompts ...string) []uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	for _, prompt := range prompts {
		task, err := a.s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: prompt})
		must(t, err)
		must(t, a.s.SetTaskArchived(context.Background(), task.ID, true))
		ids = append(ids, task.ID)
		testwait.Tick(t)
	}
	return ids
}

func promptsOf(tasks []taskEntry) (list []string) {
	for _, task := range tasks {
		list = append(list, task.Prompt)
	}
	return list
}

func TestArchivedTasks_PagesHoldEachOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ids := a.seedArchived(t, "one", "two", "three", "four", "five")
	live := a.seed(t, store.TaskStatusDone, "")

	first := a.archive(t, "?limit=2")
	if got := promptsOf(first.Tasks); !slices.Equal(got, []string{"five", "four"}) || first.Total != 5 {
		t.Fatalf("first page = %v of %d, want five and four of 5", got, first.Total)
	}
	// The task the cursor was taken from leaves the archive; the rest follows
	// all the same.
	wantReply(t, a.do(http.MethodPost, "/tasks/unarchive", toJSON(t, map[string]any{"ids": []uuid.UUID{ids[3]}})),
		http.StatusOK, fmt.Sprintf(`{"unarchived":[%q]}`, ids[3]))
	second := a.archive(t, "?limit=2&before="+url.QueryEscape(first.Next))
	if got := promptsOf(second.Tasks); !slices.Equal(got, []string{"three", "two"}) || second.Total != 4 {
		t.Fatalf("second page = %v of %d, want three and two of 4", got, second.Total)
	}
	last := a.archive(t, "?limit=2&before="+url.QueryEscape(second.Next))
	if got := promptsOf(last.Tasks); !slices.Equal(got, []string{"one"}) || last.Next != "" {
		t.Fatalf("last page = %v, next %q, want one and no next", got, last.Next)
	}

	rec := a.do(http.MethodGet, "/tasks", "")
	wantReply(t, rec, http.StatusOK, "")
	board := decode[[]taskEntry](t, rec)
	if len(board) != 2 || !slices.ContainsFunc(board, func(e taskEntry) bool { return e.ID == live }) {
		t.Errorf("the live list = %v, want the finished task and the one taken out of the archive", board)
	}
}

func TestArchivedTasks_Search(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.seedArchived(t, "fix the parser", "write docs", "test the Parser")
	page := a.archive(t, "?q=PARSER&limit=1")
	if got := promptsOf(page.Tasks); !slices.Equal(got, []string{"test the Parser"}) || page.Total != 2 {
		t.Fatalf("found %v of %d, want one of the 2 about the parser", got, page.Total)
	}
	page = a.archive(t, "?q=parser&limit=1&before="+url.QueryEscape(page.Next))
	if got := promptsOf(page.Tasks); !slices.Equal(got, []string{"fix the parser"}) || page.Next != "" {
		t.Errorf("then found %v, next %q, want the other one and no next", got, page.Next)
	}
	wantReply(t, a.do(http.MethodGet, "/tasks/archived?q=nothing", ""), http.StatusOK, `{"tasks":[],"next":"","total":0}`)
}

func TestArchivedTasks_OfAProject(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	reports := a.project(t, "Reports", "")
	ids := a.seedArchived(t, "clean up", "export", "draw")
	for _, id := range ids[1:] {
		must(t, a.s.MoveToProject(t.Context(), id, reports.ID))
		testwait.Tick(t) // which orders them
	}
	for query, want := range map[string][]string{
		"":                                  {"draw", "export", "clean up"},
		"?project=first":                    {"clean up"},
		"?project=" + reports.ID:            {"draw", "export"},
		"?q=export&project=" + reports.ID:   {"export"},
		"?limit=1&project=" + reports.ID:    {"draw"},
		"?project=one-that-was-never-there": nil,
	} {
		if got := promptsOf(a.archive(t, query).Tasks); !slices.Equal(got, want) {
			t.Errorf("%q has %q, want %q", query, got, want)
		}
	}
}

func TestArchivedTasks_OfAStatus(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ids := a.seedArchived(t, "clean up", "export", "draw")
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), ids[0], store.TaskStatusDone))
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), ids[1], store.TaskStatusCancelled))
	for query, want := range map[string]int{"": 3, "?status=done": 1, "?status=done&limit=1&project=first": 1, "?status=failed": 0} {
		if got := a.archive(t, query).Total; got != want {
			t.Errorf("%q has %d tasks, want %d", query, got, want)
		}
	}
}

func TestTaskList_QueryRefusals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for path, field := range map[string]string{
		"/archived?limit=0":     `"field":"limit"`,
		"/archived?limit=201":   `"max":200`,
		"/archived?limit=many":  `"min":1`,
		"/archived?before=long": `"field":"before"`,
		"/archived?before=12_x": `"field":"before"`,
		"?archived=true":        `"field":"archived"`,
		"?q=parser":             `"field":"q"`,
		"?limit=5":              `"field":"limit"`,
		"?project=first":        `"field":"project"`,
	} {
		rec := a.do(http.MethodGet, "/tasks"+path, "")
		wantReply(t, rec, http.StatusBadRequest, "task_list_query_invalid")
		wantReply(t, rec, http.StatusBadRequest, field)
	}
}

func TestGetTask_LiveArchivedAndDeleted(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.h.SetTombstoneRetention(3)
	id := a.seed(t, store.TaskStatusDone, "")
	read := func() taskEntry {
		t.Helper()
		rec := a.get(id, "")
		wantReply(t, rec, http.StatusOK, id.String())
		return decode[taskEntry](t, rec)
	}
	if got := read(); got.Archived || got.DeletedAt != nil || got.PurgeAt != nil {
		t.Errorf("a live task reads %+v", got)
	}
	wantReply(t, a.patch(id, `{"archived":true}`), http.StatusOK, "")
	if got := read(); !got.Archived || got.DeletedAt != nil {
		t.Errorf("an archived task reads %+v", got)
	}

	before := time.Now().Add(-time.Second)
	wantReply(t, a.do(http.MethodDelete, taskPath(id), ""), http.StatusNoContent, "")
	got := read()
	if got.DeletedAt == nil || got.DeletedAt.Before(before) || got.PurgeAt == nil || !got.PurgeAt.Equal(got.DeletedAt.AddDate(0, 0, 3)) {
		t.Fatalf("a deleted task reads %+v, want when it was deleted and 3 days later", got)
	}
	rec := a.do(http.MethodGet, "/tasks/deleted", "")
	wantReply(t, rec, http.StatusOK, "")
	list := decode[[]taskEntry](t, rec)
	if len(list) != 1 || list[0].ID != id || !list[0].DeletedAt.Equal(*got.DeletedAt) || !list[0].PurgeAt.Equal(*got.PurgeAt) {
		t.Errorf("the deleted tasks are %+v, want the same dates as the task itself", list)
	}

	id = uuid.New()
	wantReply(t, a.get(id, ""), http.StatusNotFound, "task_not_found")
}

func TestDeletedTasks_LastDeletedFirst(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	wantReply(t, a.do(http.MethodGet, "/tasks/deleted", ""), http.StatusOK, "[]")
	var ids []uuid.UUID
	for range 3 {
		ids = append(ids, a.seed(t, store.TaskStatusDone, ""))
	}
	for _, i := range []int{1, 0, 2} {
		wantReply(t, a.do(http.MethodDelete, taskPath(ids[i]), ""), http.StatusNoContent, "")
		testwait.Tick(t)
	}
	rec := a.do(http.MethodGet, "/tasks/deleted", "")
	var got []uuid.UUID
	for _, task := range decode[[]taskEntry](t, rec) {
		got = append(got, task.ID)
	}
	if want := []uuid.UUID{ids[2], ids[0], ids[1]}; !slices.Equal(got, want) {
		t.Errorf("deleted tasks = %v, want %v", got, want)
	}
}

type archivedReply struct {
	Archived   []uuid.UUID `json:"archived"`
	Unarchived []uuid.UUID `json:"unarchived"`
}

func (a *api) archiveDone(t *testing.T, body string) []uuid.UUID {
	t.Helper()
	rec := a.do(http.MethodPost, "/tasks/archive-done", body)
	wantReply(t, rec, http.StatusOK, `"archived":[`)
	return decode[archivedReply](t, rec).Archived
}

func TestArchiveDone(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first, second := a.seed(t, store.TaskStatusDone, ""), a.seed(t, store.TaskStatusDone, "")
	cancelled := a.seed(t, store.TaskStatusCancelled, "")
	waiting := a.seed(t, store.TaskStatusWaiting, "")

	some := toJSON(t, map[string]any{"ids": []uuid.UUID{first, waiting, first, uuid.New()}})
	if got := a.archiveDone(t, some); !slices.Equal(got, []uuid.UUID{first}) {
		t.Errorf("archived %v, want only the finished one that was named", got)
	}
	if got := a.archiveDone(t, some); len(got) != 0 {
		t.Errorf("archived %v again", got)
	}
	if got := a.archiveDone(t, `{"ids":[]}`); len(got) != 0 {
		t.Errorf("an empty selection archived %v", got)
	}
	if got := a.archiveDone(t, ""); len(got) != 2 || !slices.Contains(got, second) || !slices.Contains(got, cancelled) {
		t.Errorf("archived %v, want the other two finished ones", got)
	}
	if a.task(t, waiting).Archived {
		t.Error("a waiting task was archived")
	}
	wantReply(t, a.do(http.MethodPost, "/tasks/archive-done", `{"ids":["x"]}`), http.StatusBadRequest, "")
}

func TestUnarchive(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	archived := a.seedArchived(t, "one", "two")
	live := a.seed(t, store.TaskStatusDone, "")
	rec := a.do(http.MethodPost, "/tasks/unarchive", toJSON(t, map[string]any{"ids": append(archived, live)}))
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[archivedReply](t, rec).Unarchived; !slices.Equal(got, archived) {
		t.Errorf("took %v out of the archive, want %v", got, archived)
	}
	for _, body := range []string{`{}`, `{"ids":[]}`} {
		wantReply(t, a.do(http.MethodPost, "/tasks/unarchive", body), http.StatusBadRequest, "task_ids_missing")
	}
}

// When saving fails halfway, the answer names the tasks that were archived.
func TestArchiveDone_NamesWhatWasDoneBeforeAFailure(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first, second := a.seed(t, store.TaskStatusDone, ""), a.seed(t, store.TaskStatusDone, "")
	a.b.failSavesAfter(1)
	rec := a.do(http.MethodPost, "/tasks/archive-done", toJSON(t, map[string]any{"ids": []uuid.UUID{first, second}}))
	wantReply(t, rec, http.StatusInternalServerError, fmt.Sprintf(`"archived":[%q]`, first))
	if !a.task(t, first).Archived || a.task(t, second).Archived {
		t.Error("the answer does not match what was archived")
	}
}

// A person sees and changes only the tasks of their organization.
func TestTaskRecords_OfAnotherOrganizationAreHidden(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ctx := t.Context()
	theirs, err := a.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "secret", OrgID: "acme"})
	must(t, err)
	must(t, a.s.ForceUpdateTaskStatus(ctx, theirs.ID, store.TaskStatusDone))
	ids := toJSON(t, map[string]any{"ids": []uuid.UUID{theirs.ID}})
	a.signIn(t, "bob", "globex")

	wantReply(t, a.get(theirs.ID, ""), http.StatusNotFound, "task_not_found")
	wantReply(t, a.post(theirs.ID, "/move", `{"after":null}`), http.StatusNotFound, "task_not_found")
	theirBacklog, err := a.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "later", OrgID: "acme"})
	must(t, err)
	own, err := a.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "own", OrgID: "globex"})
	must(t, err)
	wantReply(t, a.post(own.ID, "/move", toJSON(t, map[string]any{"after": theirBacklog.ID})), http.StatusConflict, "task_move_after_gone")
	for _, body := range []string{"", ids} {
		if got := a.archiveDone(t, body); len(got) != 0 {
			t.Errorf("archived %v of another organization", got)
		}
	}
	must(t, a.s.SetTaskArchived(ctx, theirs.ID, true))
	if page := a.archive(t, ""); page.Total != 0 {
		t.Errorf("the archive holds %v of another organization", promptsOf(page.Tasks))
	}
	wantReply(t, a.do(http.MethodPost, "/tasks/unarchive", ids), http.StatusOK, `{"unarchived":[]}`)
	must(t, a.s.DeleteTask(ctx, theirs.ID, ""))
	wantReply(t, a.do(http.MethodGet, "/tasks/deleted", ""), http.StatusOK, "[]")
}

func TestMoveTask(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	created, err := a.s.CreateTasks(t.Context(), []store.TaskCreateOptions{{Prompt: "c"}, {Prompt: "b"}, {Prompt: "a"}})
	must(t, err)
	c, b, top := created[0].ID, created[1].ID, created[2].ID
	board := func() []string {
		t.Helper()
		return promptsOf(decode[[]taskEntry](t, a.do(http.MethodGet, "/tasks", "")))
	}
	if got := board(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("the board starts as %v", got)
	}
	steps := []struct {
		id   uuid.UUID
		body string
		want []string
	}{
		{c, `{"after":null}`, []string{"c", "a", "b"}},
		{c, toJSON(t, map[string]any{"after": top}), []string{"a", "c", "b"}},
		{top, toJSON(t, map[string]any{"after": b}), []string{"c", "b", "a"}},
		{top, toJSON(t, map[string]any{"after": b}), []string{"c", "b", "a"}},
	}
	for _, step := range steps {
		rec := a.post(step.id, "/move", step.body)
		wantReply(t, rec, http.StatusOK, "")
		if got := board(); !slices.Equal(got, step.want) {
			t.Fatalf("after %s the board is %v, want %v", step.body, got, step.want)
		}
		if got := decode[taskEntry](t, rec); got.ID != step.id || got.Prompt != step.want[got.Position] {
			t.Errorf("the answer is %+v, want the moved task at its place", got)
		}
	}

	running := a.seed(t, store.TaskStatusInProgress, "")
	wantReply(t, a.post(running, "/move", `{"after":null}`), http.StatusConflict, "task_not_in_backlog")
	for _, after := range []uuid.UUID{running, b, uuid.New()} {
		wantReply(t, a.post(b, "/move", toJSON(t, map[string]any{"after": after})), http.StatusConflict, "task_move_after_gone")
	}
	wantReply(t, a.post(uuid.New(), "/move", `{"after":null}`), http.StatusNotFound, "task_not_found")
	wantReply(t, a.post(b, "/move", `{"after":"x"}`), http.StatusBadRequest, "")
	a.b.failSavesAfter(0)
	wantReply(t, a.post(top, "/move", `{"after":null}`), http.StatusInternalServerError, "task_not_saved")
	if got := board(); !slices.Equal(got, []string{"add a parser", "c", "b", "a"}) {
		t.Errorf("the board is %v after refused moves", got)
	}
}
