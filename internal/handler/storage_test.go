// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

type storage struct {
	Bytes int64
	Tasks int
}

type freed struct{ Freed, Kept int }

func TestStorage_AddsUpAllCopies(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	idle, away, atWork := a.seed(t, store.TaskStatusWaiting, ""), a.seed(t, store.TaskStatusWaiting, ""), a.seed(t, store.TaskStatusInProgress, "")
	a.r.Disk = []runner.TaskFiles{
		{Task: idle, Bytes: 2000, Here: true}, {Task: away, Bytes: 10}, {Task: atWork, Bytes: 300, Here: true},
		{Task: uuid.New(), Bytes: 5, Here: true}, // of a workspace that is not open
	}
	rec := a.do(http.MethodGet, "/api/storage", "")
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[storage](t, rec); got != (storage{Bytes: 2315, Tasks: 1}) {
		t.Errorf("the answer is %+v", got)
	}

	a.r.FilesErr = errors.New("the disk does not answer")
	wantReply(t, a.do(http.MethodGet, "/api/storage", ""), http.StatusInternalServerError, "storage_unreadable")
	wantReply(t, a.do(http.MethodDelete, "/api/storage", ""), http.StatusInternalServerError, "storage_unreadable")
}

func TestStorage_FreesWhatNobodyUses(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	var idle []uuid.UUID
	for range 6 {
		id := a.seed(t, store.TaskStatusWaiting, "")
		idle = append(idle, id)
		a.r.Disk = append(a.r.Disk, runner.TaskFiles{Task: id, Bytes: 1, Here: true})
	}
	atWork := a.seed(t, store.TaskStatusInProgress, "")
	a.r.Disk = append(a.r.Disk, runner.TaskFiles{Task: atWork, Bytes: 1, Here: true})
	a.r.FilesStay = map[uuid.UUID]error{
		idle[0]: runner.ErrFilesInUse, // since the list was made
		idle[1]: place.ErrFilesOnlyHere,
		idle[2]: &place.Nested{Folder: "/w/app", Inside: []string{"tool/"}},
		idle[3]: &place.Unfinished{Command: "rebase", Folder: "/w/app"},
	}
	rec := a.do(http.MethodDelete, "/api/storage", "")
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[freed](t, rec); got != (freed{Freed: 2, Kept: 4}) {
		t.Errorf("the answer is %+v", got)
	}
	slices.SortFunc(a.r.PutAway, func(x, y uuid.UUID) int { return slices.Index(idle, x) - slices.Index(idle, y) })
	if !slices.Equal(a.r.PutAway, idle[4:]) {
		t.Errorf("the files of %v are deleted, want those of %v", a.r.PutAway, idle[4:])
	}

	// One that fails does not keep the others from going.
	a.r.PutAway, a.r.FilesStay = nil, map[uuid.UUID]error{idle[0]: errors.New("the disk is full")}
	wantReply(t, a.do(http.MethodDelete, "/api/storage", ""), http.StatusInternalServerError, `"code":"storage_not_freed"`)
	if len(a.r.PutAway) != 5 {
		t.Errorf("the files of %d tasks are deleted, want 5", len(a.r.PutAway))
	}
}

// TestFilesThatCannotComeBack checks what needs the files of a task when they cannot be written.
func TestFilesThatCannotComeBack(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	id, _ := a.withCopy(t, folder, "Export as CSV")
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("page")})
	a.r.FilesErr = errors.New("the disk is full")
	wantReply(t, a.do(http.MethodPost, "/previews/"+id.String(), `{}`), http.StatusConflict, "preview_without_copy")
}
