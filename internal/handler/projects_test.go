// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

func (a *api) project(t *testing.T, name, goal string) project.Project {
	t.Helper()
	rec := a.do(http.MethodPost, "/projects", body(t, map[string]any{"name": name, "goal": goal}))
	wantReply(t, rec, http.StatusCreated, `"id":`)
	return decode[project.Project](t, rec)
}

// projects returns the names of the projects, and a dot behind those that are closed.
func (a *api) projects(t *testing.T) string {
	t.Helper()
	rec := a.do(http.MethodGet, "/projects", "")
	wantReply(t, rec, http.StatusOK, "")
	var names []string
	for _, p := range decode[struct{ Projects []project.Project }](t, rec).Projects {
		if !p.Closed.IsZero() {
			p.Name += "."
		}
		names = append(names, p.Name)
	}
	return strings.Join(names, " ")
}

// taskOf makes a task with a request, and returns its ID and its project.
func (a *api) taskOf(t *testing.T, method, path string, fields map[string]any) (uuid.UUID, string) {
	t.Helper()
	rec := a.do(method, path, body(t, fields))
	wantReply(t, rec, http.StatusCreated, `"id":`)
	made := decode[store.Task](t, rec)
	return made.ID, made.Project
}

// TestProjects makes, renames, closes and opens projects. Every page that shows the workspace
// hears of it.
func TestProjects(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	page := a.connect(t, "", "")
	hears := func(want string) {
		t.Helper()
		select {
		case got := <-page.projects:
			if !strings.Contains(got, want) {
				t.Errorf("a page hears of the projects %s, want %s", got, want)
			}
		case <-time.After(waitLimit):
			t.Fatalf("a page does not hear of %s", want)
		}
	}
	if got := a.projects(t); got != "General" {
		t.Errorf("a new workspace has the projects %q", got)
	}
	hears(`"name":"General"`)
	reports := a.project(t, "Reports", "One file for the accountant.")
	hears(`"goal":"One file for the accountant."`)
	wantReply(t, a.do(http.MethodPatch, "/projects/first", `{"name":"Upkeep"}`), http.StatusOK, `"name":"Upkeep"`)
	hears(`"name":"Upkeep"`)

	at := "/projects/" + reports.ID
	for what, c := range map[string]struct {
		method, path, body string
		status             int
		code               string
	}{
		"no name":            {http.MethodPost, "/projects", `{"name":" "}`, http.StatusUnprocessableEntity, "project_name_invalid"},
		"a taken name":       {http.MethodPost, "/projects", `{"name":"upkeep"}`, http.StatusConflict, "project_name_taken"},
		"a long goal":        {http.MethodPatch, at, body(t, map[string]any{"goal": strings.Repeat("a", 2001)}), http.StatusUnprocessableEntity, "project_goal_too_long"},
		"none of this ID":    {http.MethodPatch, "/projects/gone", `{"name":"Any"}`, http.StatusNotFound, "project_not_found"},
		"the first, closing": {http.MethodPatch, "/projects/first", `{"closed":true}`, http.StatusConflict, "project_is_first"},
	} {
		if rec := a.do(c.method, c.path, c.body); rec.Code != c.status || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%s: %d %s, want %d %s", what, rec.Code, rec.Body, c.status, c.code)
		}
	}

	task, _ := a.taskOf(t, http.MethodPost, "/tasks", map[string]any{"prompt": "Export as CSV", "project": reports.ID})
	routine, in := a.taskOf(t, http.MethodPost, "/routines", map[string]any{"prompt": "Send it", "interval_minutes": 60, "project": reports.ID})
	if in != reports.ID {
		t.Errorf("a routine of the project is in %q", in)
	}
	closes := func(status int, want string) {
		t.Helper()
		wantReply(t, a.do(http.MethodPatch, at, `{"closed":true}`), status, want)
	}
	closes(http.StatusConflict, `"open":2`)
	wantReply(t, a.do(http.MethodPatch, "/routines/"+routine.String()+"/schedule", `{"enabled":false}`), http.StatusOK, "")
	closes(http.StatusConflict, `"open":1`)
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), task, store.TaskStatusCancelled))
	closes(http.StatusOK, `"closed":"`)
	if got := a.projects(t); got != "Upkeep Reports." {
		t.Errorf("the projects are %q", got)
	}
	for path, fields := range map[string]map[string]any{
		"/tasks":          {"prompt": "More", "project": reports.ID},
		"/tasks/batch":    {"tasks": []any{map[string]any{"prompt": "More", "project": reports.ID}}},
		"/notes":          {"title": "More", "project": reports.ID},
		"/agent/sessions": {"project": reports.ID},
		"/routines":       {"prompt": "More", "interval_minutes": 60, "project": reports.ID},
		"/comments/send":  {"threads": []string{}, "project": reports.ID},
		at + "/work":      {"notes": []string{}},
	} {
		wantReply(t, a.do(http.MethodPost, path, body(t, fields)), http.StatusConflict, "project_closed")
	}
	wantReply(t, a.do(http.MethodPatch, at, `{"closed":false}`), http.StatusOK, "")
	if got := a.projects(t); got != "Upkeep Reports" {
		t.Errorf("after it is open again, the projects are %q", got)
	}
}

// TestProjects_WorkGoesWhereItComesFrom checks what a task belongs to that a person did not
// begin from nothing, also when the project that it comes from is closed.
func TestProjects_WorkGoesWhereItComesFrom(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	reports := a.project(t, "Reports", "")
	rec := a.do(http.MethodPost, "/agent/sessions", body(t, map[string]any{"project": reports.ID}))
	wantReply(t, rec, http.StatusCreated, `"project":"`+reports.ID)
	chat := decode[struct{ ID string }](t, rec).ID
	from := func(proposal string) string {
		_, in := a.taskOf(t, http.MethodPost, "/tasks", map[string]any{"prompt": "p", "from_chat": map[string]any{"chat": chat, "proposal": proposal}})
		return in
	}
	if in := from("a"); in != reports.ID {
		t.Errorf("the task of a chat is in %q", in)
	}
	for _, task := range a.s.ListTasks(t.Context(), false) {
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusCancelled))
	}
	wantReply(t, a.do(http.MethodPatch, "/projects/"+reports.ID, `{"closed":true}`), http.StatusOK, "")
	if in := from("b"); in != project.First {
		t.Errorf("the task of a chat in a closed project is in %q", in)
	}
}

// TestProjects_OfATaskMadeForAnother checks the tasks that are made for a note, a comment and a
// task that is taken back, and those of a routine.
func TestProjects_OfATaskMadeForAnother(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	reports, err := f.s.Projects().Create("Reports", "")
	must(t, err)
	in := func(what string, task *store.Task) {
		t.Helper()
		if task.Project != reports.ID {
			t.Errorf("the task of %s is in %q", what, task.Project)
		}
	}

	landed := f.withCommit(t, "a.txt")
	must(t, f.s.MoveToProject(t.Context(), landed, reports.ID))
	f.r.TakenBack = f.undone()
	in("one that is taken back", f.takeBack(t, landed, http.StatusCreated, ""))

	thread := f.commentOn(t, f.repo, "a.txt", 1, "Rename it.")
	sent := f.onFiles(t, http.MethodPost, "/send", on{"threads": ids(thread), "new": true, "project": reports.ID})
	in("a comment", f.task(t, uuid.MustParse(sent[0].Receiver.ID)))

	f.writes(t, map[string]string{"title": "Ship version 2", "prompt": "Make the release."})
	n := f.writeUp(t, f.note(t, map[string]any{"text": "Ship it.", "project": reports.ID}).ID)
	wantReply(t, f.do(http.MethodPost, "/notes/"+n.ID+"/proposals/"+n.Proposals[0].ID+"/task", ""), http.StatusOK, "")
	in("a note", f.task(t, uuid.MustParse(f.readNote(t, n.ID).Proposals[0].Task)))
}

// TestProjects_Move has tasks, chats and notes go to another project, all or none of them. A
// chat about a task goes with the task.
func TestProjects_Move(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	reports := a.project(t, "Reports", "")
	task, _ := a.taskOf(t, http.MethodPost, "/tasks", map[string]any{"prompt": "Export as CSV"})
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), task, store.TaskStatusDone))
	note := a.note(t, map[string]any{"title": "Plan"}).ID
	newChat := func(fields map[string]any) string {
		rec := a.do(http.MethodPost, "/agent/sessions", body(t, fields))
		wantReply(t, rec, http.StatusCreated, `"id":`)
		return decode[struct{ ID string }](t, rec).ID
	}
	chat, about := newChat(map[string]any{}), newChat(map[string]any{"focused_task": task})
	where := func() (in [4]string) {
		in[0], in[1] = a.task(t, task).Project, a.readNote(t, note).Project
		rec := a.do(http.MethodGet, "/agent/sessions", "")
		wantReply(t, rec, http.StatusOK, "")
		for _, c := range decode[struct {
			Threads []struct{ ID, Project string }
		}](t, rec).Threads {
			switch c.ID {
			case chat:
				in[2] = c.Project
			case about:
				in[3] = c.Project
			}
		}
		return in
	}
	move := func(to string, work map[string]any, status int, want string) {
		t.Helper()
		wantReply(t, a.do(http.MethodPost, "/projects/"+to+"/work", body(t, work)), status, want)
	}
	move(reports.ID, map[string]any{"tasks": []any{task}, "notes": []string{note, "gone"}}, http.StatusNotFound, "note_not_found")
	move(reports.ID, map[string]any{"tasks": []any{task}, "chats": []string{"gone"}}, http.StatusNotFound, "chat_not_found")
	move(reports.ID, map[string]any{"notes": []string{note}, "tasks": []any{uuid.New()}}, http.StatusNotFound, "task_not_found")
	move(reports.ID, map[string]any{"tasks": []any{task}, "chats": []string{about}}, http.StatusConflict, "chat_follows_task")
	move("gone", map[string]any{"tasks": []any{task}}, http.StatusNotFound, "project_not_found")
	if got := where(); got != [4]string{} {
		t.Errorf("after refusals the work is in %q", got)
	}
	move(reports.ID, map[string]any{"tasks": []any{task}, "chats": []string{chat}, "notes": []string{note}}, http.StatusNoContent, "")
	if got := where(); got != [4]string{reports.ID, reports.ID, reports.ID, reports.ID} {
		t.Errorf("the work is in %q", got)
	}
	move("first", map[string]any{"tasks": []any{task}}, http.StatusNoContent, "")
	if got := where(); got != [4]string{"", reports.ID, reports.ID, ""} {
		t.Errorf("after the task went back, the work is in %q", got)
	}
}

// TestProjects_Specs has a spec belong to a project, and those below it, their tasks and the
// chat that answers comments on them as well.
func TestProjects_Specs(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	spectest.WriteSpec(t, repo, "export.md", "validated", "Export the week.", nil, nil)
	spectest.WriteSpec(t, repo, "export/csv.md", "validated", "As one file.", nil, nil)
	spectest.WriteSpec(t, repo, "login.md", "validated", "Sign in.", nil, nil)
	a := newManagedAPI(t, repo)
	reports := a.project(t, "Reports", "")
	type tree struct {
		Nodes []struct{ Workspace, Path, Project string }
	}
	in := func() (specs, folder string) {
		t.Helper()
		rec := a.do(http.MethodGet, "/specs/tree", "")
		wantReply(t, rec, http.StatusOK, "")
		var named []string
		for _, n := range decode[tree](t, rec).Nodes {
			folder = n.Workspace
			if n.Project == reports.ID {
				named = append(named, n.Path)
			}
		}
		slices.Sort(named)
		return strings.Join(named, " "), folder
	}
	_, folder := in()
	take := func(at, path string, status int, want string) {
		t.Helper()
		work := map[string]any{"specs": []any{map[string]any{"folder": at, "path": path}}}
		wantReply(t, a.do(http.MethodPost, "/projects/"+reports.ID+"/work", body(t, work)), status, want)
	}
	take(folder, "specs/gone.md", http.StatusNotFound, "spec_not_found")
	outside := t.TempDir()
	spectest.WriteSpec(t, outside, "export.md", "validated", "Export the week.", nil, nil)
	take(outside, "specs/export.md", http.StatusNotFound, "spec_not_found")
	if got, _ := in(); got != "" {
		t.Errorf("after refusals the project has the specs %q", got)
	}
	take(folder, "specs/export.md", http.StatusNoContent, "")
	if got, _ := in(); got != "specs/export.md specs/export/csv.md" {
		t.Errorf("the project has the specs %q", got)
	}

	wantReply(t, a.do(http.MethodPost, "/specs/transition", `{"action":"dispatch","paths":["specs/export/csv.md","specs/login.md"]}`), http.StatusCreated, "")
	for _, task := range a.s.ListTasks(t.Context(), false) {
		if want := map[string]string{"specs/export/csv.md": reports.ID}[task.SpecSourcePath]; task.Project != want {
			t.Errorf("the task of %s is in %q, want %q", task.SpecSourcePath, task.Project, want)
		}
	}
}

// TestProjects_Alone has the agents of a project change the board by themselves, unless a rule
// of the organization lets nothing start without a person. The rule leaves the choice as it is.
func TestProjects_Alone(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newAPI(t, repo).follows(t, repo)
	reports := a.project(t, "Reports", "")
	at := "/projects/" + reports.ID
	now := func() (alone bool, held string) {
		t.Helper()
		rec := a.do(http.MethodGet, "/projects", "")
		wantReply(t, rec, http.StatusOK, "")
		p := decode[struct {
			Projects []struct {
				Alone bool   `json:"alone"`
				Held  string `json:"alone_held"`
			}
		}](t, rec).Projects[1]
		return p.Alone, p.Held
	}
	if alone, held := now(); alone || held != "" {
		t.Errorf("a new project does it alone: %t, held by %q", alone, held)
	}
	wantReply(t, a.do(http.MethodPatch, at, `{"alone":true}`), http.StatusOK, `"alone":true`)
	wantReply(t, a.do(http.MethodPatch, at, `{"goal":"One file."}`), http.StatusOK, `"alone":true`)

	page := a.connect(t, "", "")
	a.says(t, rules.Rules{Alone: rules.AloneNothing})
	const why = "Acme does not allow automatic starts."
	waittest.For(t, waitLimit, func() bool {
		select {
		case got := <-page.projects:
			return strings.Contains(got, why)
		default:
			return false
		}
	})
	if alone, held := now(); !alone || held != why {
		t.Errorf("under the rule, the project does it alone: %t, held by %q", alone, held)
	}
	wantRule(t, a.do(http.MethodPatch, at, `{"alone":true}`), "rule_alone", rules.RuleAlone)
	wantReply(t, a.do(http.MethodPatch, at, `{"name":"Export"}`), http.StatusOK, why)
	a.says(t, rules.Rules{Alone: rules.AloneStart})
	if alone, held := now(); !alone || held != "" {
		t.Errorf("without the rule, the project does it alone: %t, held by %q", alone, held)
	}
	wantReply(t, a.do(http.MethodPatch, at, `{"alone":false}`), http.StatusOK, `"name":"Export"`)
	if alone, _ := now(); alone {
		t.Error("the project does it alone after that was switched off")
	}
}
