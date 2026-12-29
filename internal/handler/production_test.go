// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/production"
	"latere.ai/x/wallfacer/internal/production/productiontest"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv"
)

// connectSentry connects the fake service to the workspace, and returns the source.
func (a *api) connectSentry(t *testing.T, s *productiontest.Sentry) production.Source {
	t.Helper()
	rec := a.do(http.MethodPost, "/production/sources", toJSON(t, map[string]string{
		"kind": "sentry", "address": s.URL, "organization": productiontest.Organization, "key": productiontest.Key,
	}))
	wantReply(t, rec, http.StatusCreated, "")
	return decode[production.Source](t, rec)
}

// atProduction returns what is wrong now.
func (a *api) atProduction(t *testing.T) shipping.Production {
	t.Helper()
	rec := a.do(http.MethodGet, "/production", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[shipping.Production](t, rec)
}

// anIssue is an error that begins after now.
func anIssue(id, title string) productiontest.Issue {
	at := time.Now().Add(time.Minute)
	return productiontest.Issue{ID: id, Title: title, Count: 3, Users: 2, First: at, Last: at.Add(time.Second)}
}

// waits says how many errors the board has to say wait for the person.
func (c *boardClient) waits(t *testing.T, want int) {
	t.Helper()
	late, last := time.After(waitLimit), ""
	for {
		select {
		case last = <-c.wrong:
			var now struct{ Waits int }
			must(t, json.Unmarshal([]byte(last), &now, jsonopt.Read))
			if now.Waits == want {
				return
			}
		case <-late:
			t.Fatalf("the board says %s, want %d", last, want)
		}
	}
}

func TestProduction_FromTheErrorToItsTask(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	sentry := productiontest.NewSentry(t)
	if p := f.atProduction(t); len(p.Sources)+len(p.Errors) != 0 {
		t.Errorf("without a source: %+v", p)
	}
	source := f.connectSentry(t, sentry)
	board := f.api.connect(t, "", "")
	board.waits(t, 0)

	// The work of a task lands and gets to the users with a release.
	report := f.seed(t, store.TaskStatusDone, "")
	must(t, f.s.UpdateTaskTitle(t.Context(), report, "Weekly report"))
	hash := f.commit(t, "report.js")
	must(t, f.s.UpdateTaskCommitHashes(t.Context(), report, map[string]string{f.repo: hash}))
	f.release(t, hash, "v1.0.0", "")
	issue := anIssue("71", "TypeError: total is undefined")
	issue.Frames = []productiontest.Frame{{File: "/app/report.js", Line: 1, InApp: true}}
	sentry.Set(issue)

	p := f.atProduction(t)
	if len(p.Errors) != 1 || p.Errors[0].Since == nil || p.Errors[0].Since.Tag != "v1.0.0" || !p.Errors[0].Likely || p.Errors[0].Tasks[0].ID != report {
		t.Fatalf("the error does not name the release and the task: %s", toJSON(t, p))
	}
	board.waits(t, 1)
	at := "/production/sources/" + source.ID + "/errors/71"
	rec := f.do(http.MethodGet, at, "")
	wantReply(t, rec, http.StatusOK, "")
	details := decode[struct{ Prompt string }](t, rec)
	for _, part := range []string{"TypeError: total is undefined", "report.js:1", "v1.0.0", "Weekly report", "no instruction"} {
		if !strings.Contains(details.Prompt, part) {
			t.Errorf("the prompt does not have %q:\n%s", part, details.Prompt)
		}
	}

	// A task for it: the error waits no more.
	about := store.About{Kind: store.AboutError, Source: source.ID, ID: "71", Title: issue.Title, URL: sentry.URL + "/issues/71/"}
	rec = f.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": details.Prompt, "about": about}))
	wantReply(t, rec, http.StatusCreated, "")
	board.waits(t, 0)
	repair := f.atProduction(t).Errors[0].Repair
	if repair == nil || repair.Stage != shipping.RepairInWork || repair.Task.ID != decode[store.Task](t, rec).ID {
		t.Errorf("the repair is %+v", repair)
	}
}

// What a source says about the tasks of others is not for everybody who sees the source.
func TestProduction_TasksOfAnotherPersonAreHidden(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	sentry := productiontest.NewSentry(t)
	source := f.connectSentry(t, sentry)
	issue := anIssue("71", "TypeError: total is undefined")
	sentry.Set(issue)
	ctx := t.Context()
	about := &store.About{Kind: store.AboutError, Source: source.ID, ID: "71"}
	_, err := f.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice", OrgID: "acme", About: about})
	must(t, err)
	landed, err := f.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "a secret reason", CreatedBy: "alice", OrgID: "acme"})
	must(t, err)
	hash := f.commit(t, "report.js")
	must(t, f.s.UpdateTaskCommitHashes(ctx, landed.ID, map[string]string{f.repo: hash}))
	f.release(t, hash, "v1.0.0", "")
	for person, org := range map[string]string{"alice": "acme", "bob": "globex"} {
		f.signIn(t, person, org)
		for _, path := range []string{"/production", "/production/sources/" + source.ID + "/errors/71"} {
			rec := f.do(http.MethodGet, path, "")
			wantReply(t, rec, http.StatusOK, "total is undefined")
			for _, secret := range []string{"a secret plan", "a secret reason"} {
				if sees := strings.Contains(rec.Body.String(), secret); sees != (person == "alice") {
					t.Errorf("%s sees %q at %s: %t", person, secret, path, sees)
				}
			}
		}
	}
	f.signIn(t, "bob", "globex")
	f.api.connect(t, "", "").waits(t, 1) // the task that nobody of bob's sees is not for them
}

func TestProduction_Sources(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	sentry := productiontest.NewSentry(t)
	folder := a.folders(t)[0]
	for name, test := range map[string]struct {
		source map[string]string
		status int
		code   string
	}{
		"of no kind":                  {map[string]string{"kind": "pager"}, http.StatusUnprocessableEntity, "production_source_kind_unknown"},
		"no address":                  {map[string]string{"kind": "address", "address": "tally"}, http.StatusUnprocessableEntity, "production_address_invalid"},
		"no organization":             {map[string]string{"kind": "sentry", "address": sentry.URL, "key": "k"}, http.StatusUnprocessableEntity, "production_organization_invalid"},
		"no key":                      {map[string]string{"kind": "sentry", "address": sentry.URL, "organization": "acme"}, http.StatusUnprocessableEntity, "production_key_missing"},
		"a wrong key":                 {map[string]string{"kind": "sentry", "address": sentry.URL, "organization": "acme", "key": "k"}, http.StatusBadGateway, "production_key_refused"},
		"another organization":        {map[string]string{"kind": "sentry", "address": sentry.URL, "organization": "globex", "key": productiontest.Key}, http.StatusBadGateway, "production_not_found"},
		"no command":                  {map[string]string{"kind": "command", "folder": folder}, http.StatusUnprocessableEntity, "production_command_missing"},
		"a command somewhere else":    {map[string]string{"kind": "command", "folder": t.TempDir(), "command": "exit 0"}, http.StatusUnprocessableEntity, "production_folder_invalid"},
		"a command that fails":        {map[string]string{"kind": "command", "folder": folder, "command": "echo no such host&& exit 3"}, http.StatusBadGateway, "production_command_failed"},
		"a command that says no list": {map[string]string{"kind": "command", "folder": folder, "command": "echo all is well"}, http.StatusBadGateway, "production_not_read"},
	} {
		rec := a.do(http.MethodPost, "/production/sources", toJSON(t, test.source))
		if rec.Code != test.status || !strings.Contains(rec.Body.String(), test.code) {
			t.Errorf("%s: %d %s, want %d %s", name, rec.Code, rec.Body, test.status, test.code)
		}
		if test.code == "production_command_failed" && !strings.Contains(rec.Body.String(), "no such host") {
			t.Errorf("%s: the answer does not have what the command said: %s", name, rec.Body)
		}
	}
	source := a.connectSentry(t, sentry)
	if rec := a.do(http.MethodGet, "/production", ""); strings.Contains(rec.Body.String(), productiontest.Key) {
		t.Errorf("the key is in an answer: %s", rec.Body)
	}
	if got := a.atProduction(t).Sources; len(got) != 1 || got[0].KnownAt == nil || got[0].Problem != "" {
		t.Errorf("the source is %+v", got)
	}
	wantReply(t, a.do(http.MethodGet, "/production/sources/"+source.ID+"/errors/71", ""), http.StatusNotFound, "production_error_not_found")
	wantReply(t, a.do(http.MethodGet, "/production/sources/other/errors/71", ""), http.StatusNotFound, "production_error_not_found")
	wantReply(t, a.do(http.MethodPost, "/production/sources/other/errors/71/aside", ""), http.StatusNotFound, "production_error_not_found")

	if len(a.keys(t)) != 1 {
		t.Errorf("the keys on the computer: %v", a.keys(t))
	}
	wantReply(t, a.do(http.MethodDelete, "/production/sources/"+source.ID, ""), http.StatusNoContent, "")
	if got := a.atProduction(t).Sources; len(got) != 0 || len(a.keys(t)) != 0 {
		t.Errorf("after it was taken away: %+v, keys %v", got, a.keys(t))
	}
	a.connectSentry(t, sentry)
	wantReply(t, a.do(http.MethodDelete, "/api/workspaces/"+a.ws, ""), http.StatusOK, "")
	if len(a.keys(t)) != 0 {
		t.Errorf("the keys of a deleted workspace are still there: %v", a.keys(t))
	}
}

// keys returns the files with the keys of sources.
func (a *api) keys(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(filepath.Dir(a.env), "production-*"))
	must(t, err)
	return found
}

func TestProduction_PutAside(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	sentry := productiontest.NewSentry(t)
	source := a.connectSentry(t, sentry)
	sentry.Set(anIssue("71", "TypeError: total is undefined"), anIssue("72", "SyntaxError: bad date"))
	board := a.connect(t, "", "")
	a.atProduction(t)
	board.waits(t, 2)
	wantReply(t, a.do(http.MethodPost, "/production/sources/"+source.ID+"/errors/71/aside", ""), http.StatusNoContent, "")
	board.waits(t, 1)
	// A change of a task does not change that, so the board says nothing about it again.
	a.rename(t, a.seed(t, store.TaskStatusBacklog, ""), "Another title")
	board.next(t, "snapshot")
	board.next(t, "task-updated")
	board.next(t, "task-updated")
	if n := len(board.wrong); n > 0 {
		t.Errorf("the board said it %d times more", n)
	}
	if p := a.atProduction(t); len(p.Errors) != 1 || p.Errors[0].Fault.ID != "72" || len(p.Older) != 1 || !p.Older[0].Aside {
		t.Errorf("after one was put aside: %s", toJSON(t, p))
	}
}

func TestTask_AboutSomething(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for name, about := range map[string]store.About{
		"of no kind":      {Kind: "wish", Source: "s", ID: "1"},
		"without an ID":   {Kind: store.AboutError, Source: "s"},
		"of no source":    {Kind: store.AboutError, ID: "1"},
		"with a bad link": {Kind: store.AboutError, Source: "s", ID: "1", URL: "javascript:alert(1)"},
	} {
		rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "repair it", "about": about}))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "task_about_invalid") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "repair it", "about": store.About{Kind: store.AboutError, Source: "s", ID: "1", Title: strings.Repeat("ä", 1000), URL: "https://sentry.example/1"}}))
	wantReply(t, rec, http.StatusCreated, "")
	if about := decode[store.Task](t, rec).About; about == nil || about.ID != "1" || len([]rune(about.Title)) > 310 {
		t.Errorf("the task is about %+v", about)
	}
}

// says writes what a command prints that is a source, and returns the line that prints it.
func says(t *testing.T, folder string, faults ...string) string {
	t.Helper()
	var lines strings.Builder
	for _, title := range faults {
		at := time.Now().Add(-time.Second).Format(time.RFC3339)
		fmt.Fprintf(&lines, `{"id":%q,"title":%q,"first":%q,"last":%q}`+"\n", title, title, at, at)
	}
	must(t, os.WriteFile(filepath.Join(folder, "errors.jsonl"), []byte(lines.String()), 0o600))
	return testenv.Show("errors.jsonl")
}

// tellsOfProduction runs a test on a workspace with a command as its source, whose person
// wants to be told of errors or not. Its clock is not the real one.
func tellsOfProduction(t *testing.T, wants bool, test func(t *testing.T, a *api, folder string, told func() []notice.Notice)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a := newManagedAPI(t, t.TempDir())
		folder := a.folders(t)[0]
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, `{"name":"tally"}`), http.StatusOK, "")
		told := a.listens(t, toJSON(t, map[string]bool{"notify_production": wants}))
		wantReply(t, a.do(http.MethodPost, "/production/sources", toJSON(t, map[string]string{
			"kind": "command", "folder": folder, "command": says(t, folder),
		})), http.StatusCreated, "")
		a.automate(t)
		time.Sleep(aMoment)
		test(t, a, folder, told)
	})
}

func TestProduction_TellsOfNewErrors(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, true, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		time.Sleep(3 * constants.BoardIdleTimeout) // nobody looks at the workspace
		if !slices.Contains(a.openWorkspaces(), a.ws) {
			t.Fatal("nobody asks the source of a workspace that nobody looks at")
		}
		wantTold(t, told())
		says(t, folder, "no memory left")
		time.Sleep(6 * time.Minute)
		one := notice.Notice{Title: "New error in production", Text: "no memory left · tally", Path: "/shipping", Workspace: a.ws}
		wantTold(t, told(), one)
		time.Sleep(time.Hour)
		wantTold(t, told()) // it is known now
		says(t, folder, "no memory left", "no disk left", "no time left")
		time.Sleep(6 * time.Minute)
		wantTold(t, told(), notice.Notice{Title: "2 new errors in production", Text: "no disk left, no time left · tally", Path: "/shipping", Workspace: a.ws})
	})
}

func TestProduction_TellsNobodyWhoDoesNotWant(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, false, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		board := a.connect(t, "", "")
		says(t, folder, "no memory left")
		time.Sleep(6 * time.Minute)
		board.waits(t, 1) // the page that is open is not behind
		wantTold(t, told())
		// What the person could have seen is no news when they want to be told.
		wantReply(t, a.do(http.MethodPut, "/api/env", `{"notify_production":true}`), http.StatusNoContent, "")
		time.Sleep(6 * time.Minute)
		wantTold(t, told())
	})
}

// After a landing something may have broken, so the source is asked more often.
func TestProduction_LooksMoreOftenAfterALanding(t *testing.T) {
	t.Parallel()
	tellsOfProduction(t, true, func(t *testing.T, a *api, folder string, told func() []notice.Notice) {
		says(t, folder, "no memory left")
		time.Sleep(2 * time.Minute)
		wantTold(t, told()) // else the test says nothing
		id := a.seed(t, store.TaskStatusDone, "")
		must(t, a.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{"/src/lib": "c1"}))
		time.Sleep(aMoment + time.Minute)
		if len(told()) != 1 {
			t.Error("a minute after the landing nobody knows of the error")
		}
	})
}

func TestDay_ErrorsInProduction(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	sentry := productiontest.NewSentry(t)
	source := a.connectSentry(t, sentry)
	sentry.Set(anIssue("71", "TypeError: total is undefined"))
	want := []string{"New error in production", "TypeError: total is undefined", "/shipping"}
	if d := a.day(t); len(d.Waiting) != 1 || !slices.Equal([]string{d.Waiting[0].Title, d.Waiting[0].Text, d.Waiting[0].Path}, want) {
		t.Errorf("the day is %+v", d)
	}
	wantReply(t, a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "repair it", "about": store.About{Kind: store.AboutError, Source: source.ID, ID: "71"}})), http.StatusCreated, "")
	if d := a.day(t); len(d.Waiting) != 0 {
		t.Errorf("the day after a task was made for it is %+v", d)
	}
}
