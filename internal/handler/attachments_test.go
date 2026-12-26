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

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/store"
)

// choose sends a file as the console does when somebody drops it, and returns its ID.
func (a *api) choose(t *testing.T, name, content string) string {
	t.Helper()
	rec := a.do(http.MethodPost, "/attachments?name="+url.QueryEscape(name), content)
	wantReply(t, rec, http.StatusCreated, "")
	return decode[attachment.File](t, rec).ID.String()
}

func namesOf(files []attachment.File) []string {
	names := []string{}
	for _, f := range files {
		names = append(names, f.Name)
	}
	return names
}

const png = "\x89PNG\r\n\x1a\n"

func TestFiles_GoWithANewTaskAndWithEachOfSeveral(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	picture, log := a.choose(t, "image.png", png), a.choose(t, "server.log", "it broke")

	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "Fix it", "files": []string{picture, log, picture}}))
	wantReply(t, rec, http.StatusCreated, "")
	one := decode[store.Task](t, rec)
	if got := namesOf(one.Files); !slices.Equal(got, []string{"image.png", "server.log"}) {
		t.Errorf("the task has %v", got)
	}
	wantReply(t, a.get(one.ID, "/files/server.log"), http.StatusOK, "it broke")

	rec = a.do(http.MethodPost, "/tasks/batch", toJSON(t, map[string]any{"tasks": []map[string]any{
		{"prompt": "a", "files": []string{picture}}, {"prompt": "b", "files": []string{picture}},
	}}))
	wantReply(t, rec, http.StatusCreated, "")
	several := decode[struct{ Tasks []store.Task }](t, rec).Tasks
	for _, task := range several {
		if got := namesOf(task.Files); !slices.Equal(got, []string{"image.png"}) {
			t.Errorf("one of several has %v", got)
		}
	}
}

func TestFiles_AreRefusedAsAWhole(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	id := a.choose(t, "a.txt", "a")
	many := make([]string, 21)
	for i := range many {
		many[i] = uuid.NewString()
	}
	for name, c := range map[string]struct {
		files  []string
		status int
		code   string
	}{
		"one that is not there": {[]string{id, uuid.NewString()}, http.StatusUnprocessableEntity, "attached_file_gone"},
		"too many":              {many, http.StatusUnprocessableEntity, "attached_files_too_many"},
		"not an id":             {[]string{"../a.txt"}, http.StatusBadRequest, "invalid_body"},
	} {
		task := map[string]any{"prompt": "p", "files": c.files}
		wantReply(t, a.do(http.MethodPost, "/tasks", toJSON(t, task)), c.status, c.code)
		wantReply(t, a.do(http.MethodPost, "/tasks/batch", toJSON(t, map[string]any{"tasks": []any{map[string]any{"prompt": "first"}, task}})), c.status, c.code)
		routine := map[string]any{"prompt": "p", "files": c.files, "interval_minutes": 60}
		wantReply(t, a.do(http.MethodPost, "/routines", toJSON(t, routine)), c.status, c.code)
		if all := a.s.ListTasks(t.Context(), true); len(all) != 0 {
			t.Errorf("%s: there are %d tasks", name, len(all))
		}
	}
	wantReply(t, a.do(http.MethodPost, "/attachments?name=big.bin", strings.Repeat("x", attachment.MostBytes+1)),
		http.StatusRequestEntityTooLarge, "A file can have 25 MB at most.")
	if left, _ := filepath.Glob(filepath.Join(a.s.DataDir(), "files", "*")); len(left) != 1 {
		t.Errorf("there are %d files, and one was kept", len(left))
	}
}

func TestFiles_OfATaskInTheBacklogCanBeChanged(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	first, second := a.choose(t, "a.txt", "a"), a.choose(t, "b.txt", "b")
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "p", "files": []string{first}}))
	id := decode[store.Task](t, rec).ID
	// It has the file for itself, also when that does not wait any more.
	must(t, os.RemoveAll(filepath.Join(a.s.DataDir(), "files", first)))

	change := func(files ...string) string { return toJSON(t, map[string]any{"files": files}) }
	wantReply(t, a.patch(id, change(second, first)), http.StatusOK, "")
	if got := namesOf(a.task(t, id).Files); !slices.Equal(got, []string{"b.txt", "a.txt"}) {
		t.Errorf("the task has %v", got)
	}
	wantReply(t, a.patch(id, change(second)), http.StatusOK, "")
	wantReply(t, a.get(id, "/files/a.txt"), http.StatusNotFound, "attached_file_not_found")
	wantReply(t, a.patch(id, change(first)), http.StatusUnprocessableEntity, "attached_file_gone")
	wantReply(t, a.patch(id, `{"prompt":"other"}`), http.StatusOK, "")
	if got := a.task(t, id); got.Prompt != "other" || len(got.Files) != 1 {
		t.Errorf("another change left %q with %v", got.Prompt, namesOf(got.Files))
	}
}

func TestFiles_OfAMessage(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	rec := a.do(http.MethodPost, "/tasks", `{"prompt":"p"}`)
	id := decode[store.Task](t, rec).ID
	picture := a.choose(t, "image.png", png)
	say := func(message map[string]any) (int, string) {
		rec := a.post(id, "/feedback", toJSON(t, message))
		return rec.Code, rec.Body.String()
	}
	// A picture can be all that there is to say.
	if code, body := say(map[string]any{"message": " ", "files": []string{picture}}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := say(map[string]any{"message": "", "files": []string{}}); code != http.StatusBadRequest || !strings.Contains(body, "task_feedback_empty") {
		t.Errorf("%d %s", code, body)
	}
	if code, body := say(map[string]any{"message": "see", "files": []string{uuid.NewString()}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "attached_file_gone") {
		t.Errorf("%d %s", code, body)
	}
	inbox := a.task(t, id).Inbox
	if len(inbox) != 1 || !slices.Equal(namesOf(inbox[0].Files), []string{"image.png"}) {
		t.Fatalf("the messages are %+v", inbox)
	}
	wantReply(t, a.get(id, "/files/image.png"), http.StatusOK, png)

	// Taken back, it can be sent again with the same picture.
	wantReply(t, a.do(http.MethodDelete, taskPath(id)+"/messages/"+inbox[0].ID.String(), ""), http.StatusOK, "")
	wantReply(t, a.get(id, "/files/image.png"), http.StatusNotFound, "")
	if code, body := say(map[string]any{"message": "again", "files": []string{picture}}); code != http.StatusOK {
		t.Errorf("%d %s", code, body)
	}
}

func TestFiles_OfARoutineGoToEachOfItsTasks(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	list := a.choose(t, "list.txt", "one")
	rec := a.do(http.MethodPost, "/routines", toJSON(t, map[string]any{"prompt": "p", "interval_minutes": 60, "files": []string{list}}))
	wantReply(t, rec, http.StatusCreated, `"list.txt"`)
	routine := decode[store.Task](t, rec).ID
	must(t, os.RemoveAll(filepath.Join(a.s.DataDir(), "files")))

	run := func(want ...string) {
		t.Helper()
		before := a.s.ListTasks(t.Context(), false)
		wantReply(t, a.do(http.MethodPost, "/routines/"+routine.String()+"/trigger", ""), http.StatusAccepted, "")
		waittest.For(t, waitLimit, func() bool { return len(a.s.ListTasks(t.Context(), false)) > len(before) })
		a.settle(t)
		now := a.s.ListTasks(t.Context(), false)
		made := slices.IndexFunc(now, func(task store.Task) bool {
			return !slices.ContainsFunc(before, func(was store.Task) bool { return was.ID == task.ID })
		})
		if got := namesOf(now[made].Files); !slices.Equal(got, want) {
			t.Errorf("the task of the routine has %v, want %v", got, want)
		}
		for _, name := range want {
			wantReply(t, a.get(now[made].ID, "/files/"+name), http.StatusOK, "one")
		}
	}
	run("list.txt")
	wantReply(t, a.do(http.MethodPatch, "/routines/"+routine.String(), `{"files":[]}`), http.StatusOK, "")
	run([]string{}...)
}

// What is in a file must not act with the rights of the console, whose origin it is
// served from.
func TestFiles_AreServedSoThatNothingInThemRuns(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	for name, want := range map[string]struct{ content, kind, how string }{
		"page.html":  {"<html><script>fetch('/api/config')</script></html>", "text/plain; charset=utf-8", "inline"},
		"run.js":     {"alert(1)", "text/plain; charset=utf-8", "inline"},
		"logo.svg":   {`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`, "image/svg+xml", "inline"},
		"Bild ä.png": {png, "image/png", "inline"},
		"paper.pdf":  {"%PDF-1.7", "application/pdf", "attachment"},
		"data.bin":   {"\x00\x01", "application/octet-stream", "attachment"},
	} {
		id := a.choose(t, name, want.content)
		rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "p", "files": []string{id}}))
		task := decode[store.Task](t, rec)
		for _, path := range []string{"/attachments/" + id, taskPath(task.ID) + "/files/" + url.PathEscape(name)} {
			rec := a.do(http.MethodGet, path, "")
			wantReply(t, rec, http.StatusOK, want.content)
			head := rec.Header()
			if got := head.Get("Content-Type"); got != want.kind {
				t.Errorf("%s is served as %s", name, got)
			}
			if got := head.Get("Content-Disposition"); !strings.HasPrefix(got, want.how+"; filename") {
				t.Errorf("%s is served with %q", name, got)
			}
			if got := head.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") || !strings.HasSuffix(got, "; sandbox") {
				t.Errorf("%s is served with the policy %q", name, got)
			}
			if head.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s can be taken for something else", name)
			}
		}
	}
	task := a.seed(t, store.TaskStatusBacklog, "")
	for _, name := range []string{"..%2Ftask.json", "none.txt"} {
		wantReply(t, a.get(task, "/files/"+name), http.StatusNotFound, "attached_file_not_found")
	}
	wantReply(t, a.do(http.MethodGet, "/attachments/"+uuid.NewString(), ""), http.StatusNotFound, "attached_file_not_found")
	wantReply(t, a.do(http.MethodGet, "/attachments/x", ""), http.StatusBadRequest, "invalid_id")
}

// Whoever judges the work, or helps to write what it is about, sees what the person
// has given with it.
func TestFiles_AreToldToTheOthersWhoReadThePrompt(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newManagedAPI(t, repo)
	picture := a.choose(t, "wanted.png", png)
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "As in the picture", "files": []string{picture}}))
	id := decode[store.Task](t, rec).ID
	path := filepath.Join(a.s.DataDir(), id.String(), "files", "wanted.png")

	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: repo}, "task/x"))
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
	wantReply(t, a.post(id, "/test", ""), http.StatusOK, "testing")
	if run, _ := a.r.run(id); !strings.Contains(run.prompt, path) {
		t.Errorf("a test is told %q, without %s", run.prompt, path)
	}
}
