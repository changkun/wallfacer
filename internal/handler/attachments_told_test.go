// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// taskWithPicture creates a task with a file and returns where its agent finds it.
func taskWithPicture(t *testing.T, s *store.Store) (*store.Task, string) {
	t.Helper()
	waiting := attachment.WaitingIn(s.DataDir())
	file, err := waiting.Keep("wanted.png", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	source, err := waiting.Find(file.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "as in the picture", Files: []attachment.Source{source}})
	if err != nil {
		t.Fatal(err)
	}
	return task, filepath.Join(s.DataDir(), task.ID.String(), "files", "wanted.png")
}

func TestReviewTask_TellsTheReviewersOfTheFiles(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	reviewer := &mockVerifier{result: &wadversarial.VerifyResult{}}
	c.h.verifier = reviewer
	task, path := taskWithPicture(t, c.store)
	for _, err := range []error{
		c.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting),
		c.store.UpdateTaskResult(t.Context(), task.ID, "done", "session", "end_turn", 1),
		c.store.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{c.folder: c.folder}, "task/x"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	rec := callRoute(t, func(w http.ResponseWriter, r *http.Request) { c.h.ReviewTask(w, r, task.ID) }, http.MethodPost, "/x", "")
	wantResponse(t, rec, http.StatusAccepted, "running")
	waittest.For(t, testwait.Limit, func() bool { return len(c.h.PendingBackground()) == 0 })
	if got := reviewer.lastIn.TaskPrompt; !strings.Contains(got, path) {
		t.Errorf("the reviewers are told %q, without %s", got, path)
	}
}

func TestChat_AboutAPromptKnowsTheFilesOfTheTask(t *testing.T) {
	t.Parallel()
	c := newWaitingChats(t)
	task, path := taskWithPicture(t, c.store)
	c.send(c.chat("A", agentsession.ResumeInfo{FocusedTask: task.ID.String()}), "shorter", "accepted")
	answer := c.answers(1, "shorter")
	answer.end()
	if !strings.Contains(answer.prompt, path) {
		t.Errorf("the agent is told %q, without %s", answer.prompt, path)
	}
}

// chatWithFiles is a chat and what is sent to it with files.
type chatWithFiles struct {
	*waitingChats
	id string
}

func (c chatWithFiles) keep(name, content string) string {
	c.t.Helper()
	file, err := attachment.WaitingIn(c.store.DataDir()).Keep(name, strings.NewReader(content))
	if err != nil {
		c.t.Fatal(err)
	}
	return file.ID.String()
}

func (c chatWithFiles) sendFile(text, file string) *httptest.ResponseRecorder {
	c.t.Helper()
	return callRoute(c.t, c.h.SendAgentMessage, http.MethodPost, "/x", `{"message":"`+text+`","thread":"`+c.id+`","files":["`+file+`"]}`)
}

func (c chatWithFiles) file(name string) *httptest.ResponseRecorder {
	c.t.Helper()
	return callRoute(c.t, c.h.ServeChatFile, http.MethodGet, "/x", "", "id", c.id, "name", name)
}

// path is where the agent of the chat finds a file.
func (c chatWithFiles) path(name string) string {
	return filepath.Join(filepath.Dir(c.listed()), "threads", c.id, "files", name)
}

func TestChat_HasFiles(t *testing.T) {
	t.Parallel()
	c := chatWithFiles{waitingChats: newWaitingChats(t)}
	c.id = c.chat("A", agentsession.ResumeInfo{})
	picture := c.keep("image.png", "one")

	wantResponse(t, c.sendFile("", picture), http.StatusAccepted, "accepted")
	first := c.answers(1, c.path("image.png"))
	// The next one waits, has its own file, and is taken back with it.
	wantResponse(t, c.sendFile("and this", c.keep("image.png", "two")), http.StatusAccepted, "waits")
	wantResponse(t, c.file("image-2.png"), http.StatusOK, "two")
	waiting := c.session.Sessions().Waiting(c.id)
	if len(waiting) != 1 || len(waiting[0].Files) != 1 || waiting[0].Files[0].Name != "image-2.png" {
		t.Fatalf("%+v waits", waiting)
	}
	if code := c.takeBack(c.id, waiting[0].ID); code != http.StatusOK {
		t.Fatalf("not taken back: %d", code)
	}
	wantResponse(t, c.file("image-2.png"), http.StatusNotFound, "attached_file_not_found")

	first.end()
	c.free()
	rec := callRoute(t, c.h.GetAgentMessages, http.MethodGet, "/x?thread="+c.id, "")
	wantResponse(t, rec, http.StatusOK, `"name":"image.png"`)
	wantResponse(t, c.file("image.png"), http.StatusOK, "one")
	rec = callRoute(t, c.h.ClearAgentMessages, http.MethodDelete, "/x?thread="+c.id, "")
	wantResponse(t, rec, http.StatusOK, "")
	wantResponse(t, c.file("image.png"), http.StatusNotFound, "attached_file_not_found")
}

func TestChat_RefusesAMessageWithItsFiles(t *testing.T) {
	t.Parallel()
	c := chatWithFiles{waitingChats: newWaitingChats(t)}
	c.id = c.chat("A", agentsession.ResumeInfo{})
	wantResponse(t, c.sendFile("this", uuid.NewString()), http.StatusUnprocessableEntity, "attached_file_gone")
	// What is wrong with a command is known only after the files are in the chat.
	wantResponse(t, c.sendFile("/spec-new", c.keep("image.png", "one")), http.StatusBadRequest, "chat_spec_command_invalid")
	wantResponse(t, c.file("image.png"), http.StatusNotFound, "attached_file_not_found")
	wantResponse(t, callRoute(t, c.h.ServeChatFile, http.MethodGet, "/x", "", "id", "none", "name", "image.png"), http.StatusNotFound, "chat_not_found")
}
