// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/store"
)

// says has Ada of the organization say something about a task, and returns whether it
// is on the task then.
func (a *api) says(t *testing.T, task uuid.UUID, text string) (taken bool) {
	t.Helper()
	return a.app.TakeRemark(t.Context(), "acme", coordinator.TaskRemark{ID: uuid.NewString(), Workspace: a.ws, Task: task.String(), Person: "ada", Name: "Ada", Text: text})
}

// What others say about a task comes back to them with the task, needs its person until
// they have seen it, and changes nothing about the work.
func TestRemarks_ReachThePerson(t *testing.T) {
	listensAndShows(t, `{"notify_waiting":true}`, func(t *testing.T, a *api, others *team, told func() []notice.Notice) {
		id := a.makes(t, "add a parser", store.TaskStatusBacklog)
		a.show(t, "true")
		others.one(t)
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusWaiting))
		before := others.one(t).Tasks[0]
		time.Sleep(time.Hour)
		told()

		if !a.says(t, id, "Does it read\n\n**tabs**?") {
			t.Fatal("the task does not have it")
		}
		w := others.one(t)
		if got := w.Tasks[0]; len(got.Remarks) != 1 || got.Remarks[0].Person != "ada" || got.Remarks[0].Name != "Ada" || got.Remarks[0].Text != "Does it read\n\n**tabs**?" || !got.Since.Equal(before.Since) {
			t.Errorf("others see %+v, before %+v", got, before)
		}
		path := "/board?task=" + id.String() + "&tab=overview"
		wantTold(t, told(), notice.Notice{Title: "add a parser", Text: "Ada: Does it read **tabs**? · parser", Path: path, Workspace: a.ws, Waits: true})
		if items := a.inbox(t).Items; len(items) != 2 {
			t.Errorf("the Inbox has %+v", items)
		}
		if len(a.task(t, id).Inbox) != 0 {
			t.Error("the agent gets it")
		}

		// The next one is news again, though the first is not read yet.
		a.says(t, id, "And spaces?")
		time.Sleep(aMoment)
		wantTold(t, told(), notice.Notice{Title: "add a parser", Text: "Ada: And spaces? · parser", Path: path, Workspace: a.ws, Waits: true})

		wantReply(t, a.post(id, "/remarks/read", ""), http.StatusNoContent, "")
		if items := a.inbox(t).Items; len(items) != 1 {
			t.Errorf("after it was read, the Inbox has %+v", items)
		}
		others.got()
		wantReply(t, a.post(id, "/remarks", `{"text":" Both. "}`), http.StatusNoContent, "")
		if got := others.one(t).Tasks[0].Remarks; len(got) != 3 || got[2].Person != "" || got[2].Name != "" || got[2].Text != "Both." {
			t.Errorf("others see %+v", got)
		}
		wantTold(t, told())
	})
}

// Whoever answers from another browser has seen what they answer.
func TestRemarks_AnAnswerIsRead(t *testing.T) {
	shows(t, func(t *testing.T, a *api, _ *team) {
		id := a.makes(t, "add a parser", store.TaskStatusBacklog)
		a.show(t, "true")
		a.says(t, id, "Does it read tabs?")
		if !a.app.TakeRemark(t.Context(), "acme", coordinator.TaskRemark{ID: uuid.NewString(), Workspace: a.ws, Task: id.String(), Text: "Yes."}) {
			t.Fatal("the task does not have the answer")
		}
		if items := a.inbox(t).Items; len(items) != 0 {
			t.Errorf("the Inbox has %+v", items)
		}
	})
}

// A server can only put something on what it sees, and only once.
func TestRemarks_OnlyOnWhatOthersSee(t *testing.T) {
	shows(t, func(t *testing.T, a *api, _ *team) {
		seen := a.makes(t, "add a parser", store.TaskStatusBacklog)
		if a.says(t, seen, "Hello") {
			t.Error("a workspace that is not shown takes it")
		}
		a.show(t, "true")
		cancelled := a.makes(t, "add a printer", store.TaskStatusCancelled)
		thrown := a.makes(t, "add a lexer", store.TaskStatusBacklog)
		must(t, a.s.DeleteTask(t.Context(), thrown, ""))
		for what, id := range map[string]uuid.UUID{"a cancelled task": cancelled, "a deleted task": thrown, "no task": uuid.New()} {
			if a.says(t, id, "Hello") {
				t.Errorf("%s takes it", what)
			}
		}
		if a.says(t, seen, " \n") {
			t.Error("a task takes nothing at all")
		}
		r := coordinator.TaskRemark{ID: uuid.NewString(), Workspace: a.ws, Task: seen.String(), Person: "ada", Name: "Ada", Text: "Hello"}
		if first, again := a.app.TakeRemark(t.Context(), "acme", r), a.app.TakeRemark(t.Context(), "acme", r); !first || !again {
			t.Error("the task does not have it")
		}
		if got := a.task(t, seen).Remarks; len(got) != 1 {
			t.Errorf("the task has %+v", got)
		}
		r.ID = uuid.NewString()
		if a.app.TakeRemark(t.Context(), "chess", r) {
			t.Error("another organization puts something on it")
		}
	})
}

// Landed work is seen for a week, also when it is archived.
func TestRemarks_OnArchivedWork(t *testing.T) {
	shows(t, func(t *testing.T, a *api, _ *team) {
		id := a.makes(t, "add a parser", store.TaskStatusDone)
		must(t, a.s.SetTaskArchived(t.Context(), id, true))
		a.show(t, "true")
		if !a.says(t, id, "Thank you") {
			t.Fatal("the task does not have it")
		}
		if items := a.inbox(t).Items; len(items) != 1 {
			t.Errorf("the Inbox has %+v", items)
		}
	})
}

func TestRemarks_AnswersOfThePerson(t *testing.T) {
	a := newAPI(t)
	id := a.createTask(t, "add a parser")
	for _, text := range []string{" ", strings.Repeat("ä", 2001)} {
		wantReply(t, a.post(id, "/remarks", fmt.Sprintf(`{"text":%q}`, text)), http.StatusBadRequest, `"task_remark_invalid"`)
	}
	for i := range 60 {
		wantReply(t, a.post(id, "/remarks", fmt.Sprintf(`{"text":"%d"}`, i)), http.StatusNoContent, "")
	}
	if got := a.task(t, id).Remarks; len(got) != 50 || got[0].Text != "10" || got[49].Text != "59" {
		t.Errorf("the task has %d, from %+v", len(got), got[0])
	}
}
