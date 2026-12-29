// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// onFiles asks for the comments on files of the workspace, or changes them, and returns them.
func (a *api) onFiles(t *testing.T, method, suffix string, body any) []shownThread {
	t.Helper()
	rec := a.do(method, "/comments"+suffix, toJSON(t, body))
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct{ Threads []shownThread }](t, rec).Threads
}

// commentOn writes a comment on a line of a file, and returns its thread.
func (a *api) commentOn(t *testing.T, folder, path string, line int, text string) shownThread {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, path))
	must(t, err)
	threads := a.onFiles(t, http.MethodPost, "", on{
		"folder": folder, "path": path, "from": line, "to": line, "lines": strings.Split(string(data), "\n")[line-1], "text": text,
	})
	return threads[len(threads)-1]
}

// wrote makes a task that is done, with the last commit of the repository as its work.
func (a *api) wrote(t *testing.T, repo, title string) uuid.UUID {
	t.Helper()
	id := a.seed(t, store.TaskStatusCommitting, "sess-1")
	must(t, a.s.UpdateTaskTitle(t.Context(), id, title))
	must(t, a.s.LandedIn(t.Context(), id, repo, store.LandedCommits{Base: git(t, repo, "rev-parse", "HEAD~1"), Tip: testrepo.Tip(t, repo, "HEAD")}))
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusDone))
	return id
}

func ids(threads ...shownThread) []string {
	var all []string
	for _, t := range threads {
		all = append(all, t.ID)
	}
	return all
}

// A comment on code goes to the task that wrote the lines. All others go to one new task, with
// those on lines that several have written and those that are not committed.
func TestComments_OnCode(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	commitFile(t, repo, "store.go", "package store\n\nfunc Get() {}\n")
	a := newAPI(t, repo)
	a.hasRoomFor(t, 1)
	commitFile(t, repo, "store.go", "package store\n\nfunc Get() {}\n\nfunc Put() {}\n")
	wrote := a.wrote(t, repo, "Add Put")
	must(t, os.WriteFile(filepath.Join(repo, "new.go"), []byte("package store\n"), 0o600))

	put, get, fresh := a.commentOn(t, repo, "store.go", 5, "Return an error."), a.commentOn(t, repo, "store.go", 3, "Say what it gets."),
		a.commentOn(t, repo, "new.go", 1, "Is this used?")
	threads := a.onFiles(t, http.MethodPost, "", on{"path": "store.go", "from": 3, "to": 5, "lines": "func Get() {}\n\nfunc Put() {}", "text": "Test both."})
	both := threads[len(threads)-1]
	if put.Receiver != (receiver{"task", wrote.String(), "Add Put"}) || both.From != 3 || both.To != 5 {
		t.Errorf("the comments are %+v and %+v", put, both)
	}
	for _, thread := range []shownThread{get, fresh, both} {
		if thread.Receiver != (receiver{Kind: "task"}) || thread.State != "open" || thread.Folder != "" {
			t.Errorf("the comment %q is %+v", thread.Said[0].Text, thread)
		}
	}

	threads = a.onFiles(t, http.MethodPost, "/send", on{"threads": ids(put, get, fresh, both)})
	told, _ := a.r.run(wrote)
	if want := "**Comment 1** on `store.go`, line 5, `func Put() {}`:\n\nReturn an error."; !strings.Contains(told.prompt, want) || strings.Contains(told.prompt, "Is this used?") {
		t.Errorf("the task that wrote the line was told %q", told.prompt)
	}
	made := a.task(t, uuid.MustParse(threads[1].Receiver.ID))
	// There is room for one, which goes on already.
	if made.Title != "Comments on 2 files" || made.Status != store.TaskStatusBacklog || len(made.Comments) != 3 ||
		!strings.Contains(made.Prompt, "**Comment 1** on `store.go`, line 3, `func Get() {}`:\n\nSay what it gets.") || !strings.Contains(made.Prompt, "**Comment 3** on `store.go`, lines 3 to 5:") {
		t.Errorf("the new task is %+v", made)
	}
	for _, thread := range threads {
		if thread.State != "given" || thread.Sent != 1 {
			t.Errorf("after it was sent, the comment is %+v", thread)
		}
	}
	wantReply(t, a.do(http.MethodPost, "/comments/send", toJSON(t, on{"threads": ids(put)})), http.StatusConflict, `"code":"comment_sent"`)

	// What is said next goes to the same task, also when it did not write the lines.
	must(t, a.s.CommentsFor(made.ID).Answer(map[string]string{get.ID: "It does."}))
	threads = a.onFiles(t, http.MethodPost, "/"+get.ID, on{"text": "Where?"})
	if got := threads[1]; got.State != "open" || got.Receiver.ID != made.ID.String() || got.Task != made.ID.String() {
		t.Errorf("after another word, the comment is %+v", got)
	}
}

// The person can have a new task in place of the one that wrote the lines. One that is gone gets
// nothing, and what it was given can be sent again.
func TestComments_ToANewTask(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	commitFile(t, repo, "store.go", "package store\n")
	a := newAPI(t, repo)
	wrote := a.wrote(t, repo, "Write the store")
	first, second := a.commentOn(t, repo, "store.go", 1, "Rename it."), a.commentOn(t, repo, "store.go", 1, "Describe it.")
	threads := a.onFiles(t, http.MethodPost, "/send", on{"threads": ids(first), "new": true})
	if made := a.task(t, uuid.MustParse(threads[0].Receiver.ID)); made.ID == wrote || made.Title != "Comments on store.go" || made.Status != store.TaskStatusInProgress {
		t.Errorf("the comment went to %q, which is %s", made.Title, made.Status)
	}
	if _, told := a.r.run(wrote); told {
		t.Error("the task that wrote the line was told, too")
	}

	threads = a.onFiles(t, http.MethodPost, "/send", on{"threads": ids(second)})
	if threads[1].Receiver.ID != wrote.String() || threads[1].State != "given" {
		t.Fatalf("the second comment is %+v", threads[1])
	}
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), wrote, store.TaskStatusCancelled))
	if got := a.onFiles(t, http.MethodGet, "", nil)[1]; got.State != "open" || got.Receiver.ID != "" {
		t.Errorf("after its task was cancelled, the comment is %+v", got)
	}
}

// With several repositories, each comment is on the file of its own.
func TestComments_InSeveralRepositories(t *testing.T) {
	t.Parallel()
	one, two := newRepo(t), newRepo(t)
	a := newAPI(t, one, two)
	must(t, os.WriteFile(filepath.Join(two, "file.txt"), []byte("other\r\nlines\r\n"), 0o600))
	threads := a.onFiles(t, http.MethodPost, "", on{"folder": two, "path": "file.txt", "from": 2, "to": 2, "lines": "lines", "text": "Which?"})
	if got := threads[0]; got.Folder != two || got.From != 2 || got.Lines != "lines" {
		t.Errorf("the comment is %+v", got)
	}
	threads = a.onFiles(t, http.MethodPost, "/send", on{"threads": ids(threads...)})
	made := a.task(t, uuid.MustParse(threads[0].Receiver.ID))
	if !strings.Contains(made.Prompt, "**Comment 1** on `"+filepath.Base(filepath.Dir(two))) && !strings.Contains(made.Prompt, "**Comment 1** on `"+filepath.Base(two)+"/file.txt`") {
		t.Errorf("the agent is told %q", made.Prompt)
	}
	for body, want := range map[string]string{
		toJSON(t, on{"path": "file.txt", "text": "x"}):                                       `"code":"comment_folder_gone"`,
		toJSON(t, on{"folder": one, "path": "../" + filepath.Base(two) + "/a", "text": "x"}): `"code":"file_outside_workspace"`,
		toJSON(t, on{"folder": one, "path": "file.txt", "text": " "}):                        `"code":"comment_empty"`,
	} {
		if rec := a.do(http.MethodPost, "/comments", body); rec.Code < 400 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s is answered with %d %s", body, rec.Code, rec.Body)
		}
	}
}

// When nothing could be stored, the comments are not sent.
func TestComments_NotSent(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t, repo)
	thread := a.commentOn(t, repo, "file.txt", 1, "Which?")
	a.b.savesLeft = 0
	wantReply(t, a.do(http.MethodPost, "/comments/send", toJSON(t, on{"threads": ids(thread)})), http.StatusInternalServerError, `"code":"task_not_saved"`)
	if kept, err := a.s.Comments().Threads(); err != nil || kept[0].State() != comments.Open {
		t.Errorf("the comment is %+v (%v)", kept, err)
	}
}

// What was not sent can be changed and removed, and what is done is resolved.
func TestComments_Changed(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t, repo)
	thread := a.commentOn(t, repo, "file.txt", 1, "Which?")
	threads := a.onFiles(t, http.MethodPatch, "/"+thread.ID, on{"comment": thread.Said[0].ID, "text": "Which one?"})
	if threads[0].Said[0].Text != "Which one?" {
		t.Errorf("the comment is %+v", threads[0])
	}
	if threads = a.onFiles(t, http.MethodPatch, "/"+thread.ID, on{"resolved": true}); threads[0].State != "resolved" {
		t.Errorf("the comment is %+v", threads[0])
	}
	if threads = a.onFiles(t, http.MethodPatch, "/"+thread.ID, on{"comment": thread.Said[0].ID}); len(threads) != 0 {
		t.Errorf("there are %+v", threads)
	}
}

// Who may not see a task is not told that it exists, and does not continue it.
func TestComments_OfAHiddenTask(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	commitFile(t, repo, "store.go", "package store\n")
	a := newAPI(t, repo)
	a.signIn(t, "ada", "org")
	wrote := a.wrote(t, repo, "Secret plan")
	thread := a.commentOn(t, repo, "store.go", 1, "Rename it.")
	if thread.Receiver != (receiver{Kind: "task"}) {
		t.Errorf("the comment goes to %+v", thread.Receiver)
	}
	threads := a.onFiles(t, http.MethodPost, "/send", on{"threads": ids(thread)})
	made := a.task(t, uuid.MustParse(threads[0].Receiver.ID))
	if made.ID == wrote || made.CreatedBy != "ada" || made.OrgID != "org" {
		t.Errorf("the comment went to %+v", made)
	}
	if asked := slices.IndexFunc(made.Comments, func(c comments.Asked) bool { return c.Thread == thread.ID }); asked != 0 {
		t.Errorf("the task was asked about %+v", made.Comments)
	}
}
