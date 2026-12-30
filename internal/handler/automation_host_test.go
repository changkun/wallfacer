// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// pullOfTask puts a waiting task on the board whose pull request has a check that
// failed and the review R1.
func (f *shippingFixture) pullOfTask(t *testing.T, reviewer map[string]any) uuid.UUID {
	t.Helper()
	id := f.seedWith(t, store.TaskStatusWaiting, "", f.repo, addWorktree(t, f.repo, "task/x"))
	must(t, f.s.SetPull(context.Background(), id, f.repo, store.PullRef{ID: "PR_8", Number: 8}))
	review := map[string]any{"id": "R1", "state": "CHANGES_REQUESTED", "body": "Use a map", "author": map[string]any{"login": "anna"}}
	maps.Copy(review, reviewer)
	f.pulls = []map[string]any{{
		"id": "PR_8", "number": 8, "state": "OPEN", "headRefName": "task/x", "headRefOid": "h8",
		"statusCheckRollup": map[string]any{"contexts": map[string]any{"checkRunCountsByState": []map[string]any{{"state": "FAILURE", "count": 1}}}},
		"reviews":           map[string]any{"nodes": []map[string]any{review}},
	}}
	f.failedCheck()
	f.answers["node"] = data("node", map[string]any{"reviews": map[string]any{"nodes": []map[string]any{review}}})
	return id
}

func (f *shippingFixture) taskNow(t *testing.T, id uuid.UUID) store.Task {
	t.Helper()
	task, err := f.s.GetTask(context.Background(), id)
	must(t, err)
	return *task
}

func TestAutomation_TellsWhatTheHostSays(t *testing.T) {
	t.Parallel()
	known := map[string]any{"authorCanPushToRepository": true}
	for name, test := range map[string]struct {
		reviewer map[string]any
		on       []string
		alone    rules.Alone
		want     []string // is in what the agent is told, which is nothing when empty
		not      string   // is not
	}{
		"no switch":              {reviewer: known},
		"another switch":         {reviewer: known, on: []string{"autoimplement"}},
		"checks and a review":    {reviewer: known, on: []string{"repair"}, want: []string{"TestSum", "Use a map"}},
		"a review of a stranger": {on: []string{"repair"}, want: []string{"TestSum"}, not: "Use a map"},
		"a rule against it":      {reviewer: known, on: []string{"repair"}, alone: rules.AloneNothing},
		"a rule that allows it":  {reviewer: known, on: []string{"repair"}, alone: rules.AloneStart, want: []string{"TestSum", "Use a map"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byTag)
			f.follows(t, f.repo).says(t, rules.Rules{Alone: test.alone})
			id := f.pullOfTask(t, test.reviewer)
			f.switchOn(t, test.on...)
			task := f.taskNow(t, id)
			var told strings.Builder
			for _, m := range task.Inbox {
				told.WriteString(m.Text)
				if m.From.Kind != store.FromWallfacer {
					t.Errorf("the message is from %q", m.From.Kind)
				}
			}
			for _, want := range test.want {
				if !strings.Contains(told.String(), want) {
					t.Errorf("%q is missing in:\n%s", want, told.String())
				}
			}
			if test.not != "" && strings.Contains(told.String(), test.not) {
				t.Errorf("%q is in:\n%s", test.not, told.String())
			}
			if len(test.want) == 0 && (told.Len() > 0 || task.Status != store.TaskStatusWaiting) {
				t.Errorf("the task is %s and told:\n%s", task.Status, told.String())
			}
			if len(test.want) > 0 && task.Status != store.TaskStatusInProgress {
				t.Errorf("the task is %s", task.Status)
			}
			if reason, paused := f.pausedFor(t, "host"); paused {
				t.Errorf("the watcher is paused: %s", reason)
			}
		})
	}
}

// A task that failed, or whose agent was ended in the middle of its work, keeps what the host
// says for the person.
func TestAutomation_DoesNotStartATaskThatNeedsItsPerson(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]store.TaskStatus{"failed": store.TaskStatusFailed, "cut off": store.TaskStatusWaiting} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byTag)
			id := f.pullOfTask(t, nil)
			must(t, f.s.ForceUpdateTaskStatus(t.Context(), id, status))
			must(t, f.s.SetTaskFailureCategory(t.Context(), id, store.FailureCategorySilent))
			f.switchOn(t, "repair")
			if task := f.taskNow(t, id); task.Status != status || len(task.Inbox) != 1 {
				t.Errorf("the task is %s with %+v", task.Status, task.Inbox)
			}
		})
	}
}

func TestAutomation_RepairsABranchThatATaskBroke(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	good, bad := f.commit(t, "a.txt"), f.commit(t, "b.txt")
	f.checks = map[string]string{good: "SUCCESS", bad: "FAILURE"}
	f.failedCheck()
	repairs := func() (repairs []store.Task) {
		for _, task := range f.s.ListTasks(context.Background(), true) {
			if strings.HasPrefix(task.Title, "Repair the checks of") {
				repairs = append(repairs, task)
			}
		}
		return repairs
	}

	f.switchOn(t, "repair")
	if made := repairs(); len(made) != 0 {
		t.Errorf("the commit of a person is repaired by %+v", made)
	}

	ctx := context.Background()
	id := f.seed(t, store.TaskStatusDone, "")
	must(t, f.s.UpdateTaskBaseCommitHashes(ctx, id, map[string]string{f.repo: good}))
	must(t, f.s.UpdateTaskCommitHashes(ctx, id, map[string]string{f.repo: bad}))
	reports, err := f.s.Projects().Create("Reports", "")
	must(t, err)
	must(t, f.s.MoveToProject(ctx, id, reports.ID))
	f.switchOn(t, "repair")
	made := repairs()
	if len(made) != 1 || made[0].Project != reports.ID || made[0].Status != store.TaskStatusInProgress || !strings.Contains(made[0].Prompt, "TestSum") {
		t.Fatalf("the repairs are %+v", made)
	}

	if by := string(store.TriggerAutoPromote); !f.hasEvent(t, made[0].ID, store.EventTypeStateChange, by) {
		t.Error("the history does not say that the automation has begun with it")
	}

	// It is given up. Whether there is another try is for the person to say.
	must(t, f.s.ForceUpdateTaskStatus(ctx, made[0].ID, store.TaskStatusCancelled))
	f.switchOn(t, "repair")
	if again := repairs(); len(again) != 1 {
		t.Errorf("there are %d repairs", len(again))
	}
}

// What the automation begins leaves the server the room that it needs, and waits while no agent
// can be started. The task of the repair is in the backlog then.
func TestAutomation_RepairsWhenThereIsRoomOnTheServer(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*shippingFixture){
		"the server is full":      func(f *shippingFixture) { f.r.AgentLimit = 1 },
		"no agent can be started": func(f *shippingFixture) { f.r.circuitOpen.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newShippingFixture(t, byTag)
			wantReply(t, f.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":5}`), http.StatusNoContent, "")
			good, bad := f.commit(t, "a.txt"), f.commit(t, "b.txt")
			f.checks = map[string]string{good: "SUCCESS", bad: "FAILURE"}
			f.failedCheck()
			f.seed(t, store.TaskStatusInProgress, "")
			id := f.seed(t, store.TaskStatusDone, "")
			must(t, f.s.UpdateTaskBaseCommitHashes(t.Context(), id, map[string]string{f.repo: good}))
			must(t, f.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{f.repo: bad}))
			set(f)
			f.switchOn(t, "repair")
			for _, task := range f.s.ListTasks(t.Context(), false) {
				if strings.HasPrefix(task.Title, "Repair the checks of") {
					if task.Status != store.TaskStatusBacklog {
						t.Errorf("the repair is %s", task.Status)
					}
					return
				}
			}
			t.Error("there is no task for the repair")
		})
	}
}

// A repair that fails has checks of its own that fail, so the task would go on for ever. After
// its turns without the person it waits for them, and goes on once they have written.
func TestAutomation_EndsRepairsThatDoNotHelp(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	id := f.pullOfTask(t, nil)
	wantReply(t, f.do(http.MethodPut, "/api/workspaces/"+f.ws, `{"max_turns_alone":2}`), http.StatusOK, "")
	// round has the agent push a commit whose checks fail as well, and reports whether it goes on.
	round := func(head string) bool {
		t.Helper()
		f.become("headRefOid", head)
		f.switchOn(t, "repair")
		return f.status(t, id) == store.TaskStatusInProgress
	}
	ends := func() {
		t.Helper()
		_, err := f.s.GiveMessages(t.Context(), id, 1)
		must(t, err)
		must(t, f.s.MessagesRead(t.Context(), id))
		next, err := f.s.EndTurn(t.Context(), id, 2)
		must(t, err)
		if next != store.TaskStatusWaiting {
			t.Fatalf("the task is %s after its turn", next)
		}
	}
	for _, head := range []string{"h1", "h2"} {
		if !round(head) {
			t.Fatalf("the agent is not told that the checks of %s fail", head)
		}
		ends()
	}
	if round("h3") {
		t.Fatal("the agent goes on after two turns without its person")
	}
	if task := f.taskNow(t, id); len(task.Inbox) != 1 || !strings.Contains(task.Inbox[0].Text, "TestSum") {
		t.Errorf("what failed does not wait for the person: %+v", task.Inbox)
	}
	wantReply(t, f.do(http.MethodGet, "/api/inbox", ""), http.StatusOK, "The task had 2 turns without you")

	wantReply(t, f.post(id, "/feedback", `{"message":"Look at the seed."}`), http.StatusOK, "")
	f.settle(t)
	ends()
	if !round("h4") {
		t.Error("the agent does not go on by itself after the person has written")
	}
}

func TestAutomation_ItsSwitchForTheHostIsKept(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	wantReply(t, f.do(http.MethodPut, "/automation", `{"repair":true}`), http.StatusOK, `"repair":true`)
	ws, _, err := f.m.WorkspaceByID(f.ws)
	must(t, err)
	if s := ws.Switches(); s.Repair == nil || !*s.Repair {
		t.Errorf("stored: %+v", s)
	}
	wantReply(t, f.do(http.MethodGet, "", ""), http.StatusOK, `"github":["`+f.gh.URL+`/o/r"]`)
}
