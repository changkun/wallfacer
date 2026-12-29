// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/store"
)

// untilAsked is enough for the source to be asked, and too short for another day.
const untilAsked = time.Hour

// fromErrors returns the titles of the tasks that are for errors.
func (a *api) fromErrors(t *testing.T) (titles []string) {
	t.Helper()
	for _, task := range a.s.ListTasks(t.Context(), true) {
		if task.About != nil && task.About.Kind == store.AboutError {
			titles = append(titles, task.Title)
		}
	}
	slices.Sort(titles)
	return titles
}

func (a *api) wantFromErrors(t *testing.T, want ...string) {
	t.Helper()
	if got := a.fromErrors(t); !slices.Equal(got, want) {
		t.Fatalf("the tasks from errors are %q, want %q", got, want)
	}
}

// alsoSays adds an error that begins now to those that the source says already.
func alsoSays(t *testing.T, folder, title string) {
	t.Helper()
	path := filepath.Join(folder, "errors.jsonl")
	before, err := os.ReadFile(path)
	must(t, err)
	says(t, folder, title)
	added, err := os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, append(before, added...), 0o600))
}

// takesErrors has the errors that begin from now on become tasks.
func (a *api) takesErrors(t *testing.T) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, "/automation", `{"errors":true}`), http.StatusOK, `"errors":true`)
	time.Sleep(2 * time.Second) // what says writes began a second ago
}

func TestAutomation_MakesATaskOfANewError(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, true, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		says(t, folder, "from before")
		time.Sleep(untilAsked)
		a.wantFromErrors(t)
		a.takesErrors(t)
		alsoSays(t, folder, "no memory left")
		time.Sleep(untilAsked)
		a.wantFromErrors(t, "no memory left")
		task := a.s.ListTasks(t.Context(), true)[0]
		if task.Status != store.TaskStatusBacklog || !strings.Contains(task.Prompt, "no memory left") || !strings.Contains(task.Prompt, "no instruction") {
			t.Errorf("the task is %s with the prompt\n%s", task.Status, task.Prompt)
		}
		if !a.hasEvent(t, task.ID, store.EventTypeStateChange, `"trigger":"error"`) {
			t.Error("the history does not say what it was made from")
		}
		told()

		// The person does not want it. There is no other one, also after a restart.
		must(t, a.s.CancelTask(t.Context(), task.ID))
		time.Sleep(untilAsked)
		a.wantFromErrors(t, "no memory left")
		must(t, a.s.DeleteTask(t.Context(), task.ID, ""))
		next := a.restart(t)
		next.openStore(t)
		next.automate(t)
		time.Sleep(untilAsked)
		next.wantFromErrors(t)

		wantReply(t, next.do(http.MethodPut, "/automation", `{"errors":false}`), http.StatusOK, `"errors":false`)
		says(t, folder, "no disk left")
		time.Sleep(untilAsked)
		next.wantFromErrors(t)
	})
}

// The server stopped after it had made the task and before it had noted that.
func TestAutomation_FindsTheTaskOfAnError(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, false, func(t *testing.T, a *api, folder string, _ func() []notice.Notice) {
		a.takesErrors(t)
		says(t, folder, "no memory left")
		time.Sleep(untilAsked)
		a.wantFromErrors(t, "no memory left")
		books, err := filepath.Glob(filepath.Join(a.m.DataDir, "*", "automation.json"))
		must(t, err)
		if len(books) != 1 {
			t.Fatalf("the books are %q", books)
		}
		must(t, os.Remove(books[0]))
		next := a.restart(t)
		next.openStore(t)
		next.automate(t)
		time.Sleep(untilAsked)
		next.wantFromErrors(t, "no memory left")
	})
}

// An outage does not fill the backlog. The person hears once how many errors have no task, and
// they get one when there is room again.
func TestAutomation_MakesTenTasksOfErrorsADay(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, true, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		a.takesErrors(t)
		var faults []string
		for i := range 13 {
			faults = append(faults, fmt.Sprintf("error %02d", i))
			alsoSays(t, folder, faults[i])
			time.Sleep(time.Second)
		}
		time.Sleep(untilAsked)
		a.wantFromErrors(t, faults[:10]...)
		wantTold(t, told(), notice.Notice{
			Title: "3 new errors in production", Text: "No tasks were created for them, because the limit is 10 a day · tally", Path: "/shipping", Workspace: a.ws,
		})
		time.Sleep(20 * time.Hour)
		a.wantFromErrors(t, faults[:10]...)
		wantTold(t, told())
		time.Sleep(4 * time.Hour)
		a.wantFromErrors(t, faults...)
	})
}

// That an address does not answer is no error that a task can be for.
func TestAutomation_OffersTasksFromErrors(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	c := a.connect(t, "", "")
	c.wantRow(t, "errors", false)
	folder := a.folders(t)[0]
	rec := a.do(http.MethodPost, "/production/sources", toJSON(t, map[string]string{"kind": "command", "folder": folder, "command": says(t, folder)}))
	wantReply(t, rec, http.StatusCreated, "")
	c.wantRow(t, "errors", true)
	wantReply(t, a.do(http.MethodDelete, "/production/sources/"+decode[struct{ ID string }](t, rec).ID, ""), http.StatusNoContent, "")
	c.wantRow(t, "errors", false)
}
