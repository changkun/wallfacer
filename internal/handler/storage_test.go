// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

type storage struct {
	Copies []struct {
		Task            uuid.UUID
		Title           string
		Workspace, Name string
		Bytes           int64
		Here            bool
	}
	Others int64
}

func TestStorage_ListsTheLargestFirst(t *testing.T) {
	t.Parallel()
	one, two := t.TempDir(), t.TempDir()
	a := newManagedAPI(t, one, two)
	small, big := a.seed(t, store.TaskStatusWaiting, ""), a.seed(t, store.TaskStatusWaiting, "")
	must(t, a.s.UpdateTaskTitle(t.Context(), big, "Export as CSV"))
	a.r.Disk = []runner.TaskFiles{{Task: small, Bytes: 10}, {Task: big, Bytes: 2000, Here: true}, {Task: uuid.New(), Bytes: 5}}
	rec := a.do(http.MethodGet, "/api/storage", "")
	wantReply(t, rec, http.StatusOK, "")
	got := decode[storage](t, rec)
	if len(got.Copies) != 2 || got.Copies[0].Task != big || got.Copies[1].Task != small || got.Others != 5 {
		t.Fatalf("the answer is %+v", got)
	}
	if first := got.Copies[0]; first.Title != "Export as CSV" || first.Bytes != 2000 || !first.Here || first.Workspace != a.ws {
		t.Errorf("the largest is %+v", first)
	}
	if want := filepath.Base(one) + " + " + filepath.Base(two); got.Copies[0].Name != want {
		t.Errorf("a workspace without a name is called %q, want %q", got.Copies[0].Name, want)
	}
	if got.Copies[1].Here || got.Copies[1].Title != small.String()[:8] {
		t.Errorf("the other is %+v", got.Copies[1])
	}

	a.r.FilesErr = errors.New("the disk does not answer")
	wantReply(t, a.do(http.MethodGet, "/api/storage", ""), http.StatusInternalServerError, "storage_unreadable")
}

func TestStorage_PutsFilesAway(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.seed(t, store.TaskStatusWaiting, "")
	wantReply(t, a.do(http.MethodDelete, "/api/storage/"+id.String(), ""), http.StatusOK, "")
	for code, err := range map[string]error{
		"task_files_in_use":              runner.ErrFilesInUse,
		"task_files_only_here":           runner.ErrFilesOnlyHere,
		"task_files_nested":              &runner.Nested{Folder: "/w/app", Inside: []string{"tool/"}},
		"task_git_operation_in_progress": &runner.Unfinished{Command: "rebase", Folder: "/w/app"},
	} {
		a.r.FilesErr = err
		wantReply(t, a.do(http.MethodDelete, "/api/storage/"+id.String(), ""), http.StatusConflict, `"code":"`+code+`"`)
	}
	wantReply(t, a.do(http.MethodDelete, "/api/storage/"+uuid.NewString(), ""), http.StatusNotFound, `"code":"task_not_found"`)
	wantReply(t, a.do(http.MethodDelete, "/api/storage/x", ""), http.StatusBadRequest, "")
	a.r.FilesErr = errors.New("the disk is full")
	wantReply(t, a.do(http.MethodDelete, "/api/storage/"+id.String(), ""), http.StatusInternalServerError, `"code":"internal"`)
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
