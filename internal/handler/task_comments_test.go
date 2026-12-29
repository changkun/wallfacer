// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

type shownThread struct {
	ID, Folder, Path, Lines, State string
	Task                           string
	Removed                        bool
	From, To, Sent                 int
	Said                           []comments.Comment
	Receiver                       receiver
}

type receiver struct{ Kind, ID, Name string }

// comments asks for the comments on the changes of a task, or changes them, and returns them.
func (a *api) comments(t *testing.T, id uuid.UUID, method, suffix string, body any) []shownThread {
	t.Helper()
	data, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	rec := a.do(method, taskPath(id)+"/comments"+suffix, string(data))
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct{ Threads []shownThread }](t, rec).Threads
}

type on map[string]any

// changedTask is a task that waits and has changed the lines of file.go.
func changedTask(t *testing.T) (a *api, id uuid.UUID, write func(string)) {
	t.Helper()
	repo := newRepo(t)
	commitFile(t, repo, "store.go", "package store\n\nfunc Get() error {\n\treturn nil\n}\n")
	wt := addWorktree(t, repo, "task/a")
	write = func(text string) { must(t, os.WriteFile(filepath.Join(wt, "store.go"), []byte(text), 0o600)) }
	write("package store\n\nfunc Get() error {\n\treturn err\n}\n")
	a = newAPI(t, repo)
	return a, a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt), write
}

// A comment on the changes of a task goes to its agent with the next message, and the answer
// is below it, at the line that the agent wrote instead.
func TestTaskComments_ReachTheAgent(t *testing.T) {
	t.Parallel()
	a, id, write := changedTask(t)
	if got := a.comments(t, id, http.MethodGet, "", nil); len(got) != 0 {
		t.Fatalf("a task has %+v before anybody wrote", got)
	}
	a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "from": 4, "to": 4, "lines": "\treturn err", "text": "Wrap it."})
	threads := a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "removed": true, "from": 4, "to": 4, "lines": "\treturn nil", "text": "Why?"})
	if len(threads) != 2 || threads[0].State != "open" || threads[0].From != 4 || threads[0].Lines != "\treturn err" ||
		!threads[1].Removed || threads[1].Lines != "\treturn nil" {
		t.Fatalf("the task has %+v", threads)
	}

	send := on{"message": "Two things:", "comments": []string{threads[0].ID, threads[1].ID}}
	data, err := json.Marshal(send, jsonopt.Write)
	must(t, err)
	wantReply(t, a.post(id, "/feedback", string(data)), http.StatusOK, "resumed")
	told, _ := a.r.run(id)
	for _, want := range []string{
		"Two things:\n\n**Comment 1** on `store.go`, line 4, `return err`:\n\nWrap it.",
		"**Comment 2** on `store.go`, line 4 of the file before your changes, `return nil`:\n\nWhy?",
	} {
		if !strings.Contains(told.prompt, want) {
			t.Errorf("the agent was told %q, want %q in it", told.prompt, want)
		}
	}
	threads = a.comments(t, id, http.MethodGet, "", nil)
	if threads[0].State != "given" || threads[0].Sent != 1 {
		t.Errorf("after it was sent, the thread is %+v", threads[0])
	}
	// From another window that has not seen it.
	wantReply(t, a.post(id, "/feedback", string(data)), http.StatusOK, "waits")
	if inbox := a.task(t, id).Inbox; len(inbox[len(inbox)-1].Comments) != 0 {
		t.Errorf("the comments were sent twice: %+v", inbox)
	}
	wantReply(t, a.post(id, "/feedback", `{"message":" ","comments":["`+threads[0].ID+`"]}`), http.StatusConflict, `"code":"comment_sent"`)

	write("package store\n\nimport \"fmt\"\n\nfunc Get() error {\n\treturn fmt.Errorf(\"get: %w\", err)\n}\n")
	must(t, a.s.CommentsOn(id).Answer(map[string]string{threads[0].ID: "It is wrapped."}))
	threads = a.comments(t, id, http.MethodPatch, "/"+threads[0].ID, on{"resolved": true})
	if got := threads[0]; got.From != 6 || !strings.Contains(got.Lines, "fmt.Errorf") || got.State != "resolved" || len(got.Said) != 2 || !got.Said[1].Agent {
		t.Errorf("after the agent has changed the line, the thread is %+v", got)
	}
	threads = a.comments(t, id, http.MethodPost, "/"+threads[0].ID, on{"text": "Name the task, too."})
	if got := threads[0]; got.State != "open" {
		t.Errorf("after another word, the thread is %+v", got)
	}
}

// Who writes about a line that the agent has changed meanwhile still says it. The comment is at
// the line when it is somewhere else, and otherwise beside no line.
func TestTaskComments_OnWhatWasSeen(t *testing.T) {
	t.Parallel()
	a, id, write := changedTask(t)
	write("package store\n\n// Get reads.\nfunc Get() error {\n\treturn wrapped(err)\n}\n")
	for lines, want := range map[string]shownThread{
		"\treturn err":       {From: 0, Lines: "\treturn err"},
		"func Get() error {": {From: 4, Lines: "func Get() error {"},
	} {
		threads := a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "from": 9, "to": 9, "lines": lines, "text": "Why?"})
		if got := threads[len(threads)-1]; got.From != want.From || got.Lines != want.Lines || got.State != "open" {
			t.Errorf("the comment on %q is at %+v", lines, got)
		}
	}
	gone := a.comments(t, id, http.MethodPost, "", on{"path": "file.txt", "from": 1, "to": 1, "lines": "a", "text": "Keep it."})[2]
	wantReply(t, a.post(id, "/feedback", `{"comments":["`+gone.ID+`"]}`), http.StatusOK, "resumed")
	if told, _ := a.r.run(id); !strings.Contains(told.prompt, "on `file.txt`, on lines that are not there any more, `a`:") {
		t.Errorf("the agent was told %q", told.prompt)
	}
}

// Numbers are not used twice, and what is taken back is not sent any more.
func TestTaskComments_WaitWithTheirMessage(t *testing.T) {
	t.Parallel()
	a, id, _ := changedTask(t)
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress))
	comment := func(text string) string {
		threads := a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "from": 4, "to": 4, "lines": "\treturn err", "text": text})
		last := threads[len(threads)-1].ID
		wantReply(t, a.post(id, "/feedback", `{"comments":["`+last+`"]}`), http.StatusOK, "waits")
		return last
	}
	comment("Wrap it.")
	second := comment("Rename it.")
	inbox := a.task(t, id).Inbox
	if len(inbox) != 2 || inbox[1].Text != "" || !strings.HasPrefix(inbox[1].Said(), "**Comment 2** on ") {
		t.Fatalf("the task is told %+v", inbox)
	}
	wantReply(t, a.do(http.MethodDelete, taskPath(id)+"/messages/"+inbox[1].ID.String(), ""), http.StatusOK, "ok")
	threads := a.comments(t, id, http.MethodGet, "", nil)
	if threads[0].State != "given" || threads[1].State != "open" {
		t.Errorf("the threads are %+v, want the second one to be open again", threads)
	}
	threads = a.comments(t, id, http.MethodPatch, "/"+second, on{"comment": threads[1].Said[0].ID, "text": "Name it Find."})
	if threads[1].Said[0].Text != "Name it Find." {
		t.Errorf("the comment says %q", threads[1].Said[0].Text)
	}
	if left := a.comments(t, id, http.MethodPatch, "/"+second, on{"comment": threads[1].Said[0].ID}); len(left) != 1 {
		t.Errorf("a comment without a text is still there: %+v", left)
	}
	third := comment("Test it.")
	if said := a.task(t, id).Inbox[1].Said(); !strings.HasPrefix(said, "**Comment 3** on ") {
		t.Errorf("the next one is told as %q, want number 3", said)
	}
	// A task that is cancelled takes nothing, and its comment is as before.
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusCancelled))
	a.comments(t, id, http.MethodPost, "/"+third, on{"text": "Soon."})
	wantReply(t, a.post(id, "/feedback", `{"comments":["`+third+`"]}`), http.StatusConflict, `"code":"task_reads_no_messages"`)
	if threads := a.comments(t, id, http.MethodGet, "", nil); threads[1].State != "open" || threads[1].Sent != 1 {
		t.Errorf("a comment that could not be sent is %+v", threads[1])
	}
}

func TestTaskComments_Refused(t *testing.T) {
	t.Parallel()
	a, id, _ := changedTask(t)
	thread := a.comments(t, id, http.MethodPost, "", on{"path": "store.go", "from": 3, "to": 4, "lines": "func Get() error {\n\treturn err", "text": "Wrap it."})[0]
	must(t, a.s.CommentsOn(id).Give([]comments.Asked{{No: 1, Thread: thread.ID, Upto: thread.Said[0].ID}}, id.String(), ""))
	for name, tt := range map[string]struct {
		method, path, body string
		code               int
		want               string
	}{
		"no words":              {http.MethodPost, "", `{"path":"store.go","from":4,"to":4,"lines":"\treturn err","text":" "}`, http.StatusBadRequest, "comment_empty"},
		"no words in an answer": {http.MethodPost, "/" + thread.ID, `{"text":" "}`, http.StatusBadRequest, "comment_empty"},
		"an answer to nothing":  {http.MethodPost, "/x", `{"text":"x"}`, http.StatusNotFound, "comment_not_found"},
		"what the agent has":    {http.MethodPatch, "/" + thread.ID, `{"comment":"` + thread.Said[0].ID + `","text":"x"}`, http.StatusConflict, "comment_sent"},
	} {
		if rec := a.do(tt.method, taskPath(id)+"/comments"+tt.path, tt.body); rec.Code != tt.code || !strings.Contains(rec.Body.String(), `"code":"`+tt.want+`"`) {
			t.Errorf("%s: %d %s, want %d %s", name, rec.Code, rec.Body, tt.code, tt.want)
		}
	}
	wantReply(t, a.do(http.MethodGet, taskPath(uuid.New())+"/comments", ""), http.StatusNotFound, "task_not_found")
	must(t, os.WriteFile(filepath.Join(a.s.DataDir(), id.String(), "comments.json"), []byte("{"), 0o600))
	wantReply(t, a.do(http.MethodGet, taskPath(id)+"/comments", ""), http.StatusInternalServerError, "comments_not_read")
	wantReply(t, a.post(id, "/feedback", `{"message":"x","comments":["`+thread.ID+`"]}`), http.StatusInternalServerError, "comments_not_read")
}

// A task that works in several folders names each of them.
func TestTaskComments_SeveralFolders(t *testing.T) {
	t.Parallel()
	one, two := newRepo(t), newRepo(t)
	first, second := addWorktree(t, one, "task/a"), addWorktree(t, two, "task/a")
	for _, wt := range []string{first, second} {
		must(t, os.WriteFile(filepath.Join(wt, "file.txt"), []byte("changed in "+filepath.Base(wt)+"\n"), 0o600))
	}
	a := newAPI(t, one, two)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", one, first)
	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{one: first, two: second}, "task/a"))
	line := "changed in " + filepath.Base(second)
	wantReply(t, a.post(id, "/comments", `{"path":"file.txt","from":1,"to":1,"lines":"`+line+`","text":"x"}`), http.StatusConflict, `"code":"comment_folder_gone"`)
	thread := a.comments(t, id, http.MethodPost, "", on{"folder": filepath.Base(two), "path": "file.txt", "from": 1, "to": 1, "lines": line, "text": "Why?"})[0]
	wantReply(t, a.post(id, "/feedback", `{"comments":["`+thread.ID+`"]}`), http.StatusOK, "resumed")
	if told, _ := a.r.run(id); !strings.Contains(told.prompt, "on `"+filepath.Base(two)+"/file.txt`, line 1") {
		t.Errorf("the agent was told %q, want the name of the folder", told.prompt)
	}
}
