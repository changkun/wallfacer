// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
)

type fileReply struct {
	Folder string         `json:"folder"`
	Hash   string         `json:"hash"`
	State  hookfile.State `json:"state"`
	Fault  string         `json:"fault"`
	Hooks  hooks.Hooks    `json:"hooks"`
	Before *hooks.Hooks   `json:"before"`
}

// bringHooks gives a server a book of answers, and its first folder a file with hooks.
func (a *api) bringHooks(t *testing.T, content string) (book *hookfile.Book, file *hookfile.File) {
	t.Helper()
	book, err := hookfile.Open(a.config)
	must(t, err)
	a.app.SetHookFiles(book)
	return book, a.hooksBecome(t, content)
}

// hooksBecome gives the first folder another version of the file.
func (a *api) hooksBecome(t *testing.T, content string) *hookfile.File {
	t.Helper()
	folder := a.folders(t)[0]
	must(t, os.WriteFile(filepath.Join(folder, hookfile.Name), []byte(content), 0o600))
	file, err := hookfile.Read(t.Context(), computer.New(), folder, "")
	must(t, err)
	a.r.Files = map[string][]*hookfile.File{folder: {file}}
	return file
}

func (a *api) hookFile(t *testing.T) fileReply {
	t.Helper()
	files := a.hookFiles(t)
	if len(files) != 1 {
		t.Fatalf("there are %d files: %+v", len(files), files)
	}
	return files[0]
}

func (a *api) hookFiles(t *testing.T) []fileReply {
	t.Helper()
	rec := a.do(http.MethodGet, "/hooks", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct {
		Files []fileReply `json:"files"`
	}](t, rec).Files
}

func (a *api) answerHooks(t *testing.T, file *hookfile.File, answer hookfile.State, status int, says string) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, "/hooks/trust", toJSON(t, map[string]string{"folder": file.Folder, "hash": file.Sum, "answer": string(answer)})), status, says)
}

// firstOf is the command of the first hook that runs when an agent is done.
func firstOf(h hooks.Hooks) string { return h[hooks.Done][0].Run }

func TestHookFiles_ThePersonAnswers(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir(), t.TempDir())
	_, first := a.bringHooks(t, "hooks: {done: [{run: first}]}")

	if got := a.hookFile(t); got.State != hookfile.Asks || got.Folder != first.Folder || firstOf(got.Hooks) != "first" || got.Before != nil {
		t.Fatalf("before the answer: %+v", got)
	}
	a.answerHooks(t, first, "", http.StatusUnprocessableEntity, "hook_answer_invalid")
	a.answerHooks(t, first, hookfile.Asks, http.StatusUnprocessableEntity, "hook_answer_invalid")
	second := a.hooksBecome(t, "hooks: {done: [{run: second}]}")
	a.answerHooks(t, first, hookfile.Allowed, http.StatusConflict, "hook_file_changed")
	if got := a.hookFile(t); got.State != hookfile.Asks {
		t.Fatalf("a version is allowed that the person has not read: %+v", got)
	}
	a.answerHooks(t, second, hookfile.Allowed, http.StatusOK, "")
	if got := a.hookFile(t); got.State != hookfile.Allowed || got.Hash != second.Sum {
		t.Errorf("after the answer: %+v", got)
	}

	a.hooksBecome(t, "hooks: {done: [{run: third}]}")
	if got := a.hookFile(t); got.State != hookfile.Asks || firstOf(got.Hooks) != "third" || got.Before == nil || firstOf(*got.Before) != "second" {
		t.Errorf("after a change: %+v", got)
	}
	broken := a.hooksBecome(t, "hooks: {done: 7}")
	if got := a.hookFile(t); got.State != hookfile.Asks || !strings.HasPrefix(got.Fault, "Line 1 of wallfacer.yaml ") {
		t.Errorf("one that cannot be used: %+v", got)
	}
	a.answerHooks(t, broken, hookfile.Allowed, http.StatusUnprocessableEntity, "hook_file_invalid")
	a.answerHooks(t, broken, hookfile.Never, http.StatusOK, "")
	if got := a.hookFile(t); got.State != hookfile.Never {
		t.Errorf("after never: %+v", got)
	}
}

// Of several versions the one that waits for an answer is shown.
func TestHookFiles_TheVersionThatAsks(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	book, lands := a.bringHooks(t, "hooks: {done: [{run: lands}]}")
	begins := a.hooksBecome(t, "hooks: {done: [{run: begins}]}")
	a.r.Files[lands.Folder] = []*hookfile.File{lands, begins}
	for _, c := range []struct {
		allowed *hookfile.File
		shown   string
	}{{lands, "begins"}, {begins, "lands"}} {
		must(t, book.Allow(c.allowed))
		if got := a.hookFile(t); firstOf(got.Hooks) != c.shown {
			t.Errorf("shown is %s, want %s", firstOf(got.Hooks), c.shown)
		}
	}
}

// There is nothing to ask about a file in which no hook and no moment is named.
func TestHookFiles_WithoutHooks(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.bringHooks(t, "hooks: {}")
	if got := a.hookFiles(t); len(got) != 0 {
		t.Errorf("a file without hooks is shown: %+v", got)
	}
	a.hooksBecome(t, "hooks: {made: []}")
	if got := a.hookFile(t); got.State != hookfile.Asks {
		t.Errorf("one that has nothing run after checkout: %+v", got)
	}
}

// A task that waits for the answer goes on after it, where it stood.
func TestHookFiles_ATaskGoesOnAfterTheAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		_, file := a.bringHooks(t, "hooks: {made: [{run: make}]}")
		a.automate(t)
		id := a.seed(t, store.TaskStatusInProgress, "")
		a.r.HoldHooks(map[uuid.UUID]bool{id: true}, nil)
		_, err := a.s.HoldForHooks(t.Context(), id, store.HeldHooks{Moment: hooks.Made, Folder: file.Folder})
		must(t, err)
		time.Sleep(time.Hour)
		a.wantStarts(t, 0)
		if got := a.task(t, id); got.Status != store.TaskStatusWaiting || got.HeldHooks == nil {
			t.Fatalf("the task is %s, held at %+v", got.Status, got.HeldHooks)
		}

		a.r.HoldHooks(nil, nil)
		a.answerHooks(t, file, hookfile.Allowed, http.StatusOK, "")
		a.wantStarts(t, 1)
		if got := a.task(t, id); got.Status != store.TaskStatusInProgress || got.HeldHooks != nil {
			t.Errorf("after the answer the task is %s, held at %+v", got.Status, got.HeldHooks)
		}
	})
}

// A part of a task waits for the answer too, when its lead has changed the file. The person is told
// so by the name of the task, and the lead is not called for it.
func TestHookFiles_APartGoesOnAfterTheAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		told := a.listens(t, `{"notify_waiting":true}`)
		_, file := a.bringHooks(t, "hooks: {made: [{run: make}]}")
		lead := a.seed(t, store.TaskStatusWaiting, "sess-1")
		part := a.seedPart(t, lead, "import", store.TaskStatusInProgress)
		a.r.HoldHooks(map[uuid.UUID]bool{part: true}, nil)
		a.automate(t)
		time.Sleep(aMoment) // the person is told of what comes after that
		_, err := a.s.HoldForHooks(t.Context(), part, store.HeldHooks{Moment: hooks.Made, Folder: file.Folder})
		must(t, err)
		time.Sleep(time.Hour)
		a.wantStarts(t, 0)
		if got := told(); len(got) != 1 || got[0].Title != "Hooks to allow in "+filepath.Base(file.Folder) || !strings.HasPrefix(got[0].Text, "“add a parser” is waiting for them") {
			t.Errorf("the person is told %+v", got)
		}

		a.r.HoldHooks(nil, nil)
		a.answerHooks(t, file, hookfile.Allowed, http.StatusOK, "")
		a.wantStarts(t, 1)
		if got := a.task(t, part); got.Status != store.TaskStatusInProgress || got.HeldHooks != nil {
			t.Errorf("after the answer the part is %s, held at %+v", got.Status, got.HeldHooks)
		}
	})
}

// Automation starts nothing before the answer. What the person starts is up to them.
func TestHookFiles_NothingStartsByItself(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		_, file := a.bringHooks(t, "hooks: {made: [{run: make}]}")
		a.r.HoldHooks(nil, file)
		a.createTask(t, "add a parser")
		time.Sleep(time.Minute) // after an hour the board would be closed, and open with this as no news
		wantTold(t, told())     // nothing would start by itself
		wantReply(t, a.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, "")
		time.Sleep(time.Hour)
		a.wantStarts(t, 0)
		about := "Hooks to allow in " + filepath.Base(file.Folder)
		path := "/settings?tab=hooks&repository=" + url.QueryEscape(file.Folder)
		wantTold(t, told(), notice.Notice{Title: about, Text: "No task starts until you allow them · parser", Path: path, Workspace: a.ws, Waits: true})
		if items := a.inbox(t).Items; len(items) != 1 || items[0].Title != about || items[0].At.IsZero() {
			t.Errorf("what waits for the person is %+v", items)
		}

		a.r.HoldHooks(nil, nil)
		a.answerHooks(t, file, hookfile.Allowed, http.StatusOK, "")
		a.wantStarts(t, 1)
		time.Sleep(time.Hour)
		wantTold(t, told())
	})
}

// What a person has started is not held up, although it had to wait for room.
func TestHookFiles_WhatThePersonHasStarted(t *testing.T) {
	waits(t, func(t *testing.T, a *api, _ func() []notice.Notice) {
		_, file := a.bringHooks(t, "hooks: {made: [{run: make}]}")
		a.r.HoldHooks(nil, file)
		a.createTask(t, "add a parser")
		mine := a.createTask(t, "add a printer")
		must(t, a.s.SetQueued(t.Context(), mine, true))
		wantReply(t, a.do(http.MethodPut, "/automation", `{"autoimplement":true}`), http.StatusOK, "")
		time.Sleep(time.Hour)
		if runs := a.r.RunCalls(); !slices.Equal(runs, []uuid.UUID{mine}) {
			t.Errorf("%v were started, want only %s", runs, mine)
		}
	})
}

// Several tasks that wait for the same answer are one notice.
func TestHookFiles_OneNoticeForAllTasks(t *testing.T) {
	waits(t, func(t *testing.T, a *api, told func() []notice.Notice) {
		_, file := a.bringHooks(t, "hooks: {done: [{run: make}]}")
		first, second := a.seed(t, store.TaskStatusInProgress, ""), a.seed(t, store.TaskStatusInProgress, "")
		a.r.HoldHooks(map[uuid.UUID]bool{first: true, second: true}, nil)
		for _, id := range []uuid.UUID{first, second} {
			_, err := a.s.HoldForHooks(t.Context(), id, store.HeldHooks{Moment: hooks.Done, Folder: file.Folder})
			must(t, err)
		}
		time.Sleep(time.Hour)
		if got := told(); len(got) != 1 || got[0].Title != "Hooks to allow in "+filepath.Base(file.Folder) || !strings.HasPrefix(got[0].Text, "“add a parser” is waiting for them") {
			t.Errorf("the person is told %+v", got)
		}
	})
}
