// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/store"
)

type programs struct {
	Programs []preview.Program `json:"programs"`
}

// savePrograms saves how the app of the workspace starts.
func (a *api) savePrograms(t *testing.T, list ...preview.Program) []preview.Program {
	t.Helper()
	rec := a.do(http.MethodPut, "/api/workspaces/"+a.ws, toJSON(t, programs{list}))
	wantReply(t, rec, http.StatusOK, "")
	return decode[programs](t, rec).Programs
}

// withCopy adds a task that waits and has a copy of the folder.
func (a *api) withCopy(t *testing.T, folder, title string) (id uuid.UUID, dir string) {
	t.Helper()
	id, dir = a.seed(t, store.TaskStatusWaiting, "s"), t.TempDir()
	a.rename(t, id, title)
	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{folder: dir}, "task/x"))
	return id, dir
}

// until returns the previews that the stream tells of, once they are as fn says.
func (c *boardClient) until(t *testing.T, what string, fn func([]preview.State) bool) []preview.State {
	t.Helper()
	late, last := time.After(20*time.Second), ""
	for {
		select {
		case last = <-c.previews:
			var now []preview.State
			must(t, json.Unmarshal([]byte(last), &now, jsonopt.Read))
			if fn(now) {
				return now
			}
		case <-late:
			t.Fatalf("waited for %s, and the last of the previews is %s", what, last)
		}
	}
}

func TestProgramsOfAWorkspace(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	web := preview.Program{Name: "web", Folder: folder, Within: "frontend", Start: "npm run dev", Variables: ".env.local"}
	if got := a.savePrograms(t, web); !slices.Equal(got, []preview.Program{web}) {
		t.Errorf("saved %+v, want %+v", got, web)
	}
	with := func(fn func(*preview.Program)) string {
		p := web
		fn(&p)
		return toJSON(t, programs{[]preview.Program{p}})
	}
	for body, code := range map[string]string{
		with(func(p *preview.Program) { p.Name = "" }):                                     "program_name_invalid",
		with(func(p *preview.Program) { p.Start = "" }):                                    "program_without_command",
		with(func(p *preview.Program) { p.Within = "../other" }):                           "program_folder_invalid",
		with(func(p *preview.Program) { p.Folder = "/elsewhere" }):                         "program_folder_invalid",
		toJSON(t, programs{[]preview.Program{web, web}}):                                   "program_name_taken",
		toJSON(t, programs{slices.Repeat([]preview.Program{web}, preview.MostPrograms+1)}): "programs_too_many",
	} {
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, body), http.StatusUnprocessableEntity, code)
	}
	if got := decode[programs](t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{}`)).Programs; !slices.Equal(got, []preview.Program{web}) {
		t.Errorf("after requests that were refused or say nothing of them: %+v", got)
	}
	// A program goes with its folder.
	rec := a.do(http.MethodPut, "/api/workspaces/"+a.ws, toJSON(t, map[string]any{"folders": []string{t.TempDir()}}))
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[programs](t, rec).Programs; len(got) != 0 {
		t.Errorf("after the folder has left: %+v", got)
	}
}

func TestProgramsThatTheRepositoriesName(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	must(t, os.WriteFile(filepath.Join(folder, "Procfile"), []byte("web: bin/web\n"), 0o600))
	a := newManagedAPI(t, folder)
	rec := a.do(http.MethodGet, "/previews/proposals", "")
	wantReply(t, rec, http.StatusOK, "")
	found := decode[struct {
		Programs []preview.Found `json:"programs"`
	}](t, rec).Programs
	if len(found) != 1 || found[0].File != "Procfile" {
		t.Fatalf("found %+v", found)
	}
	// It can be saved as it is.
	a.savePrograms(t, found[0].Program)
}

func TestPreviewOfATask(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	id, dir := a.withCopy(t, folder, "Export as CSV")
	c := a.connect(t, "", "")
	c.until(t, "no preview", func(s []preview.State) bool { return len(s) == 0 })
	at := "/previews/" + id.String()

	wantReply(t, a.do(http.MethodPost, at, `{}`), http.StatusConflict, "preview_without_programs")
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("page")})
	wantReply(t, a.do(http.MethodPost, at, `{}`), http.StatusAccepted, "")
	runs := func(of string) func([]preview.State) bool {
		return func(s []preview.State) bool {
			return slices.ContainsFunc(s, func(p preview.State) bool { return p.Of == of && p.Programs[0].Phase == preview.Running })
		}
	}
	now := c.until(t, "the page of the task", runs(id.String()))
	if got := getText(t, now[0].Programs[0].Address); !sameFolder(t, got, dir) {
		t.Errorf("the page is that of %s, want the copy %s", got, dir)
	}

	// The folder of the person beside it.
	wantReply(t, a.do(http.MethodPost, "/previews/folder", `{}`), http.StatusAccepted, "")
	now = c.until(t, "the page of the folder", runs(preview.Folder))
	if len(now) != 2 {
		t.Errorf("previews: %+v", now)
	}

	// The output is there from its beginning, and ends with the program.
	output := make(chan string, 1)
	go func() {
		rec := a.do(http.MethodGet, at+"/output?program=web", "")
		output <- rec.Header().Get("Content-Type") + "\n" + rec.Body.String()
	}()
	wantReply(t, a.do(http.MethodDelete, at, ""), http.StatusOK, "")
	c.until(t, "the folder alone", func(s []preview.State) bool { return len(s) == 1 && s[0].Of == preview.Folder })
	select {
	case got := <-output:
		// It may have been asked for after the end.
		if !strings.Contains(got, "$ ") && !strings.Contains(got, "preview_not_found") {
			t.Errorf("output = %q", got)
		}
	case <-time.After(waitLimit):
		t.Error("the output does not end")
	}
	wantReply(t, a.do(http.MethodGet, at+"/output?program=web", ""), http.StatusNotFound, "preview_not_found")
	wantReply(t, a.do(http.MethodDelete, at, ""), http.StatusOK, "") // twice does no harm

	// A task that has not worked has no copy, and does not run in the folder instead.
	idle := a.seed(t, store.TaskStatusBacklog, "")
	wantReply(t, a.do(http.MethodPost, "/previews/"+idle.String(), `{}`), http.StatusConflict, "preview_without_copy")
	// The work has landed, and the copy is gone.
	must(t, os.RemoveAll(dir))
	wantReply(t, a.do(http.MethodPost, at, `{}`), http.StatusConflict, "preview_without_copy")
	wantReply(t, a.do(http.MethodPost, "/previews/"+uuid.NewString(), `{}`), http.StatusNotFound, "task_not_found")
}

// The hooks make a working copy ready, and are repeated when the person asks for it. Nothing
// runs in the folder of the person, who may be using what is installed there.
func TestPreviewMakesTheCopyReady(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	id, _ := a.withCopy(t, folder, "Export as CSV")
	made := make(chan string, 1)
	a.r.MakeReadyFn = func(task uuid.UUID, repeat bool, beside io.Writer) error {
		made <- fmt.Sprintf("%s %t", task, repeat)
		_, err := fmt.Fprintln(beside, "added 12 packages")
		return err
	}
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("silent")})
	for body, repeats := range map[string]string{`{}`: "false", `{"prepare": true}`: "true"} {
		wantReply(t, a.do(http.MethodPost, "/previews/"+id.String(), body), http.StatusAccepted, "")
		if got := <-made; got != id.String()+" "+repeats {
			t.Errorf("after %s: %s", body, got)
		}
	}
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("exit", "0")})
	for of, want := range map[string]string{id.String(): "added 12 packages\n$ ", preview.Folder: "$ "} {
		wantReply(t, a.do(http.MethodPost, "/previews/"+of, `{}`), http.StatusAccepted, "")
		if rec := a.do(http.MethodGet, "/previews/"+of+"/output?program=web", ""); !strings.HasPrefix(rec.Body.String(), want) {
			t.Errorf("the output of %s is %q, want %q at its beginning", of, rec.Body, want)
		}
		wantReply(t, a.do(http.MethodDelete, "/previews/"+of, ""), http.StatusOK, "")
	}
}

func TestPreviewOutput(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("exit", "3")})
	c := a.connect(t, "", "")
	wantReply(t, a.do(http.MethodPost, "/previews/folder", `{}`), http.StatusAccepted, "")
	c.until(t, "the end", func(s []preview.State) bool { return len(s) == 1 && s[0].Programs[0].Phase == preview.Ended })
	rec := a.do(http.MethodGet, "/previews/folder/output?program=web", "")
	wantReply(t, rec, http.StatusOK, "")
	if got := rec.Body.String(); !strings.HasSuffix(strings.TrimSpace(got), "gives up") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("%s: %q", rec.Header().Get("Content-Type"), got)
	}
	wantReply(t, a.do(http.MethodGet, "/previews/folder/output?program=api", ""), http.StatusNotFound, "preview_not_found")
}

func TestPreviewsAreNotWithoutEnd(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir(), t.TempDir())
	folder := a.folders(t)[0]
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("silent")})
	wantReply(t, a.do(http.MethodPost, "/previews/folder", `{}`), http.StatusAccepted, "")
	for i := range preview.AtOnce - 1 {
		id, _ := a.withCopy(t, folder, "Task "+string(rune('A'+i)))
		wantReply(t, a.do(http.MethodPost, "/previews/"+id.String(), `{}`), http.StatusAccepted, "")
	}
	late, _ := a.withCopy(t, folder, "Task Z")
	rec := a.do(http.MethodPost, "/previews/"+late.String(), `{}`)
	wantReply(t, rec, http.StatusConflict, "previews_too_many")
	both := "The folder of " + filepath.Base(a.folders(t)[0]) + " + " + filepath.Base(a.folders(t)[1])
	for _, name := range []string{"Task A", "Task E", both} {
		if body := rec.Body.String(); !strings.Contains(body, `"`+name+`"`) {
			t.Errorf("the answer does not name %s, which runs: %s", name, body)
		}
	}
}

// People of one organization see the tasks of their own, and the previews of these.
func TestPreviewsOfTasksThatTheViewerSees(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := a.folders(t)[0]
	a.savePrograms(t, preview.Program{Name: "web", Folder: folder, Start: previewtest.App("silent")})
	var of []string
	for _, org := range []string{"ours", "theirs"} {
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: org, OrgID: org})
		must(t, err)
		must(t, a.s.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{folder: t.TempDir()}, "task/x"))
		wantReply(t, a.do(http.MethodPost, "/previews/"+task.ID.String(), `{}`), http.StatusAccepted, "")
		of = append(of, task.ID.String())
	}
	a.signIn(t, "me", "ours")
	seen := a.connect(t, "", "").until(t, "a preview", func(s []preview.State) bool { return len(s) > 0 })
	if len(seen) != 1 || seen[0].Of != of[0] {
		t.Errorf("seen: %+v", seen)
	}
	wantReply(t, a.do(http.MethodDelete, "/previews/"+of[1], ""), http.StatusNotFound, "task_not_found")
	wantReply(t, a.do(http.MethodGet, "/previews/"+of[1]+"/output?program=web", ""), http.StatusNotFound, "task_not_found")
	wantReply(t, a.do(http.MethodPost, "/previews/"+of[1], `{}`), http.StatusNotFound, "task_not_found")
}

func getText(t *testing.T, address string) string {
	t.Helper()
	resp, err := http.Get(address)
	must(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	must(t, err)
	return string(body)
}

// sameFolder compares two paths of which one can lead over a link.
func sameFolder(t *testing.T, a, b string) bool {
	t.Helper()
	x, err := os.Stat(a)
	must(t, err)
	y, err := os.Stat(b)
	must(t, err)
	return os.SameFile(x, y)
}
