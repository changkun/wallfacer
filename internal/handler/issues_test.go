// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// issueFixture is a workspace with folders that come from the repositories o/one and o/two, and
// with one that comes from nowhere.
type issueFixture struct {
	*api
	gh *githubtest.Server
	// open are the issues of a repository by its name. One without an entry cannot be read.
	open map[string][]map[string]any
	// text is the one issue that can be read.
	text map[string]any
}

func newIssueFixture(t *testing.T) *issueFixture {
	t.Helper()
	f := &issueFixture{gh: githubtest.New(t), open: map[string][]map[string]any{}}
	from := func(name string) string {
		folder := newRepo(t)
		git(t, folder, "remote", "add", "origin", f.gh.URL+"/o/"+name+".git")
		return folder
	}
	f.api = newManagedAPI(t, from("one"), from("two"), from("one"), newRepo(t))
	f.gh.Graph(func(_, _ string, vars map[string]any) any {
		issues, reachable := f.open[vars["name"].(string)]
		switch {
		case !reachable:
			return map[string]any{
				"data":   map[string]any{"repository": map[string]any{"issues": nil, "issue": nil}},
				"errors": []any{map[string]any{"type": "FORBIDDEN", "message": "Resource not accessible by integration"}},
			}
		case vars["number"] == nil:
			return map[string]any{"data": map[string]any{
				"viewer": map[string]any{"login": "me"}, "repository": map[string]any{"issues": map[string]any{"nodes": issues}},
			}}
		case f.text != nil && vars["number"] == f.text["number"]:
			return data("repository", map[string]any{"issue": f.text})
		}
		return map[string]any{
			"data":   map[string]any{"repository": map[string]any{"issue": nil}},
			"errors": []any{map[string]any{"type": "NOT_FOUND", "message": "Could not resolve to an Issue"}},
		}
	})
	f.h.SetGitHub(github.NewConnection(func() github.App { return f.gh.App }, f.gh.Connected("me")))
	return f
}

// issue is one as GitHub lists it. The person is to do those that are given to them.
func (f *issueFixture) issue(repo string, number, daysAgo int, assignees ...string) map[string]any {
	var given []map[string]any
	for _, login := range assignees {
		given = append(given, map[string]any{"login": login})
	}
	return map[string]any{
		"number": number, "title": fmt.Sprintf("%s %d", repo, number), "url": fmt.Sprintf("%s/o/%s/issues/%d", f.gh.URL, repo, number),
		"updatedAt": time.Date(2026, 3, 30-daysAgo, 0, 0, 0, 0, time.UTC), "author": map[string]any{"login": "bob"}, "assignees": map[string]any{"nodes": given},
	}
}

type issues struct {
	Issues []struct {
		Tracker, Source, ID string
		Mine                bool
		Task                *struct{ ID, Title string }
	}
	Unread []struct {
		Tracker, Code, Message string
		Sources                []string
	}
	Unconnected []string
}

func (f *issueFixture) list(t *testing.T) issues {
	t.Helper()
	rec := f.do(http.MethodGet, "/issues", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[issues](t, rec)
}

func (i issues) String() string {
	var all []string
	for _, issue := range i.Issues {
		if issue.Tracker == "linear" {
			all = append(all, issue.ID)
		} else {
			all = append(all, issue.Source+"#"+issue.ID)
		}
	}
	return strings.Join(all, " ")
}

// missing says what could not be read, by its code.
func (i issues) missing() string {
	var all []string
	for _, u := range i.Unread {
		all = append(all, strings.Join(append([]string{u.Tracker, u.Code}, u.Sources...), " "))
	}
	return strings.Join(all, ", ")
}

func TestIssues_OfAllRepositories(t *testing.T) {
	t.Parallel()
	f := newIssueFixture(t)
	f.open["one"] = []map[string]any{f.issue("one", 5, 1), f.issue("one", 3, 9, "me", "anna")}
	f.open["two"] = []map[string]any{f.issue("two", 7, 0, "anna"), f.issue("two", 6, 4)}
	got := f.list(t)
	if got.String() != "o/one#3 o/two#7 o/one#5 o/two#6" || !got.Issues[0].Mine || got.Issues[1].Mine || len(got.Unread) != 0 {
		t.Errorf("the issues are %s, %+v", got, got)
	}

	// What can be read is shown, and it is said what is missing.
	delete(f.open, "two")
	if got := f.list(t); got.String() != "o/one#3 o/one#5" || got.missing() != "github issues_forbidden o/two" || !strings.Contains(got.Unread[0].Message, "cannot read issues") {
		t.Errorf("with one that cannot be read there are %s, without %+v", got, got.Unread)
	}
	delete(f.open, "one")
	wantReply(t, f.do(http.MethodGet, "/issues", ""), http.StatusForbidden, "issues_forbidden")
}

func TestIssues_NameTheTaskThatIsForThem(t *testing.T) {
	t.Parallel()
	f := newIssueFixture(t)
	f.open["one"], f.open["two"] = []map[string]any{f.issue("one", 5, 1)}, []map[string]any{f.issue("two", 5, 2)}
	task := func(source, prompt string, by string) *store.Task {
		created, err := f.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
			Prompt: prompt, CreatedBy: by, OrgID: "acme", About: &store.About{Kind: store.AboutIssue, Source: source, ID: "5"},
		})
		must(t, err)
		testwait.Tick(t)
		return created
	}
	f.signIn(t, "alice", "acme")
	task("o/two", "the first", "alice")
	last := task("O/Two", "the second", "alice") // GitHub does not look at the case
	cancelled := task("o/two", "a cancelled one", "alice")
	must(t, f.s.ForceUpdateTaskStatus(t.Context(), cancelled.ID, store.TaskStatusCancelled))
	got := f.list(t)
	if got.Issues[0].Task != nil || got.Issues[1].Task == nil || got.Issues[1].Task.ID != last.ID.String() || got.Issues[1].Task.Title != "the second" {
		t.Errorf("the tasks are %+v and %+v", got.Issues[0].Task, got.Issues[1].Task)
	}

	f.signIn(t, "bob", "globex")
	if got := f.list(t); got.Issues[1].Task != nil {
		t.Errorf("another person sees the task %+v", got.Issues[1].Task)
	}
}

func TestAnIssueBecomesATask(t *testing.T) {
	t.Parallel()
	f := newIssueFixture(t)
	f.open["elsewhere"] = nil // a repository that is not in the workspace
	f.text = f.issue("elsewhere", 12, 0)
	f.text["number"], f.text["title"], f.text["body"] = 12.0, "The wrong week", "It has the wrong week."
	f.text["comments"] = map[string]any{"totalCount": 0, "nodes": []any{}}
	page := f.gh.URL + "/o/elsewhere/issues/12"
	rec := f.do(http.MethodGet, "/issues/text?url="+queryEscape(page+"#issuecomment-1"), "")
	wantReply(t, rec, http.StatusOK, "")
	issue := decode[struct {
		About  store.About
		Prompt string
	}](t, rec)
	want := store.About{Kind: store.AboutIssue, Tracker: store.TrackerGitHub, Source: "o/elsewhere", ID: "12", Title: "The wrong week", URL: page}
	if issue.About != want || !strings.HasPrefix(issue.Prompt, "Resolve the issue #12 of o/elsewhere.") || !strings.Contains(issue.Prompt, "\n> It has the wrong week.") {
		t.Errorf("the issue is %+v", issue)
	}

	issue.About.Closes = true
	rec = f.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": issue.Prompt, "about": issue.About}))
	wantReply(t, rec, http.StatusCreated, "")
	if about := decode[store.Task](t, rec).About; about == nil || *about != issue.About {
		t.Errorf("the task is about %+v", about)
	}

	for address, code := range map[string]string{
		f.gh.URL + "/o/elsewhere/issues/13": "issue_not_found",
		f.gh.URL + "/o/secret/issues/12":    "issues_forbidden",
		f.gh.URL + "/o/elsewhere/pull/12":   "issue_address_invalid",
		"https://example.com/o/r/issues/12": "issue_address_invalid",
	} {
		if rec := f.do(http.MethodGet, "/issues/text?url="+queryEscape(address), ""); rec.Code < 400 || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%s: %d %s, want %s", address, rec.Code, rec.Body, code)
		}
	}
}

func TestATaskCanBeForAnIssueNoMore(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	about := store.About{Kind: store.AboutIssue, Source: "o/r", ID: "12", Title: "The wrong week", Closes: true}
	rec := a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "x", "about": about}))
	wantReply(t, rec, http.StatusCreated, "")
	at := "/tasks/" + decode[store.Task](t, rec).ID.String()
	change := func(body string) *store.About {
		rec := a.do(http.MethodPatch, at, body)
		wantReply(t, rec, http.StatusOK, "")
		return decode[store.Task](t, rec).About
	}
	if got := change(`{"prompt":"y"}`); got == nil || *got != about {
		t.Errorf("after another change the task is about %+v", got)
	}
	about.Closes = false
	if got := change(toJSON(t, map[string]any{"about": about})); got == nil || *got != about {
		t.Errorf("the task is about %+v", got)
	}
	for _, wrong := range []string{`{"about":{"kind":"issue","source":"o"}}`, `{"about":"x"}`} {
		wantReply(t, a.do(http.MethodPatch, at, wrong), http.StatusUnprocessableEntity, "task_about_invalid")
	}
	if got := change(`{"about":null}`); got != nil {
		t.Errorf("the task is still about %+v", got)
	}
}

func TestATaskNamesAnIssueAsGitHubDoes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for source, id := range map[string]string{
		"o": "12", "o/r/x": "12", "o/r\nCloses o/other": "12", "o/r ": "12", "": "12",
		"o/r": "0", "o/s": "x", "o/t": "12\n", "o/u": "-1", "o/v": "", "o/w": strings.Repeat("9", 19),
	} {
		about := store.About{Kind: store.AboutIssue, Source: source, ID: id}
		wantReply(t, a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "x", "about": about})), http.StatusUnprocessableEntity, "task_about_invalid")
	}
}

func TestATaskNamesAnIssueAsLinearDoes(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	add := func(about store.About) *httptest.ResponseRecorder {
		return a.do(http.MethodPost, "/tasks", toJSON(t, map[string]any{"prompt": "x", "about": about}))
	}
	good := store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "ENG-12", Closes: true}
	rec := add(good)
	wantReply(t, rec, http.StatusCreated, "")
	if about := decode[store.Task](t, rec).About; about == nil || *about != good {
		t.Errorf("the task is about %+v", about)
	}
	for _, wrong := range []store.About{
		{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "12"},
		{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "eng-12"},
		{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "OPS", ID: "ENG-12"},
		{Kind: store.AboutIssue, Tracker: store.TrackerGitHub, Source: "ENG", ID: "ENG-12"},
		{Kind: store.AboutIssue, Tracker: "jira", Source: "ENG", ID: "ENG-12"},
		{Kind: store.AboutError, Tracker: store.TrackerLinear, Source: "s", ID: "1"},
	} {
		wantReply(t, add(wrong), http.StatusUnprocessableEntity, "task_about_invalid")
	}
}

func TestIssues_WithoutGitHub(t *testing.T) {
	t.Parallel()
	f := newIssueFixture(t)
	f.h.SetGitHub(github.NewConnection(func() github.App { return f.gh.App }, &githubtest.Kept{}))
	wantReply(t, f.do(http.MethodGet, "/issues", ""), http.StatusOK, `{"issues":[],"unread":[],"unconnected":["github"]}`)
	wantReply(t, f.do(http.MethodGet, "/issues/text?url="+queryEscape(f.gh.URL+"/o/one/issues/1"), ""), http.StatusUnauthorized, "github_not_connected")
	f.h.SetGitHub(nil)
	for _, path := range []string{"/issues", "/issues/text?url=x"} {
		wantReply(t, f.do(http.MethodGet, path, ""), http.StatusServiceUnavailable, "github_not_set_up")
	}

	alone := newManagedAPI(t, newRepo(t))
	alone.h.SetGitHub(github.NewConnection(func() github.App { return f.gh.App }, f.gh.Connected("me")))
	wantReply(t, alone.do(http.MethodGet, "/issues", ""), http.StatusOK, `{"issues":[],"unread":[],"unconnected":[]}`)
}

// linearIssue is one that changed some days before the newest of issueFixture.
func linearIssue(name string, daysAgo int) lineartest.Issue {
	return lineartest.Issue{Name: name, Title: name + " is wrong", Author: "anna", UpdatedAt: time.Date(2026, 3, 30-daysAgo, 0, 0, 0, 0, time.UTC)}
}

func TestIssues_OfBothTrackersAreOneList(t *testing.T) {
	t.Parallel()
	f, there := newIssueFixture(t), lineartest.New(t, "ENG", "OPS")
	f.open["one"], f.open["two"] = []map[string]any{f.issue("one", 5, 1), f.issue("one", 3, 9, "me")}, nil
	mine := linearIssue("OPS-4", 8)
	mine.Mine = true
	closed := linearIssue("ENG-2", 0)
	closed.State = "completed"
	there.Set(linearIssue("ENG-1", 0), closed, mine, linearIssue("OPS-5", 3))
	f.reachLinear(there)
	if got := f.list(t); got.String() != "o/one#3 o/one#5" || len(got.Unread) != 0 || !slices.Equal(got.Unconnected, []string{"linear"}) {
		t.Errorf("before Linear is connected there are %s, without %v, and %v are not connected", got, got.Unread, got.Unconnected)
	}
	f.connectLinear(t, there)
	if got := f.list(t); got.String() != "OPS-4 o/one#3 ENG-1 o/one#5 OPS-5" || len(got.Unread) != 0 || !got.Issues[0].Mine || got.Issues[0].Source != "OPS" {
		t.Errorf("the issues are %s, %+v", got, got)
	}

	created, err := f.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
		Prompt: "x", About: &store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "ENG-1"},
	})
	must(t, err)
	for _, issue := range f.list(t).Issues {
		if is := issue.Task != nil && issue.Task.ID == created.ID.String(); is != (issue.ID == "ENG-1") {
			t.Errorf("the task of %s is %+v", issue.ID, issue.Task)
		}
	}

	// The code of a workspace is seldom about all teams.
	wantReply(t, f.do(http.MethodPut, "/api/workspaces/"+f.ws, `{"linear_teams":["OPS","GONE","OPS"]}`), http.StatusOK, `"linear_teams":["GONE","OPS"]`)
	if got := f.list(t); got.String() != "OPS-4 o/one#3 o/one#5 OPS-5" || got.missing() != "linear linear_not_found GONE" {
		t.Errorf("of the chosen teams there are %s, without %v", got, got.Unread)
	}
	wantReply(t, f.do(http.MethodPut, "/api/workspaces/"+f.ws, `{"linear_teams":[]}`), http.StatusOK, `"linear_teams":[]`)
	if got := f.list(t); len(got.Unread) != 0 || len(got.Issues) != 5 {
		t.Errorf("of all teams again there are %s, without %v", got, got.Unread)
	}
}

func TestIssues_WhenOneTrackerCannotBeRead(t *testing.T) {
	t.Parallel()
	f, there := newIssueFixture(t), lineartest.New(t, "ENG", "OPS")
	f.open["one"], f.open["two"] = []map[string]any{f.issue("one", 5, 1)}, nil
	there.Set(linearIssue("ENG-1", 0))
	f.connectLinear(t, there)
	for _, tt := range []struct {
		field, missing string
	}{
		{"viewer", "linear linear_unavailable"},
		{"teams", "linear linear_unavailable ENG OPS"},
	} {
		there.Refuse(tt.field, lineartest.Unavailable)
		if got := f.list(t); got.String() != "o/one#5" || got.missing() != tt.missing {
			t.Errorf("without the %s there are %s, without %v", tt.field, got, got.Unread)
		}
		there.Refuse(tt.field, lineartest.Refusal{})
	}

	clear(f.open)
	if got := f.list(t); got.String() != "ENG-1" || got.missing() != "github issues_forbidden o/one o/two" {
		t.Errorf("without GitHub there are %s, without %v", got, got.Unread)
	}
	// Who works with Linear alone misses nothing of GitHub.
	f.h.SetGitHub(github.NewConnection(func() github.App { return f.gh.App }, &githubtest.Kept{}))
	if got := f.list(t); got.String() != "ENG-1" || len(got.Unread) != 0 || !slices.Equal(got.Unconnected, []string{"github"}) {
		t.Errorf("without a connection to GitHub there are %s, without %v, and %v are not connected", got, got.Unread, got.Unconnected)
	}

	there.Refuse("", lineartest.WrongKey)
	for range 2 {
		if got := f.list(t); got.missing() != "linear linear_connection_ended" || !slices.Equal(got.Unconnected, []string{"github", "linear"}) {
			t.Errorf("with a key that has ended %v are not connected, without %v", got.Unconnected, got.Unread)
		}
	}
	wantReply(t, f.do(http.MethodDelete, "/api/linear", ""), http.StatusNoContent, "")
	wantReply(t, f.do(http.MethodGet, "/issues", ""), http.StatusOK, `{"issues":[],"unread":[],"unconnected":["github","linear"]}`)
}

func TestAnIssueOfLinearBecomesATask(t *testing.T) {
	t.Parallel()
	f, there := newIssueFixture(t), lineartest.New(t, "ENG")
	issue := linearIssue("ENG-12", 0)
	issue.Text = "It has the wrong week."
	there.Set(issue)
	f.reachLinear(there)
	page := "https://linear.app/" + lineartest.Workspace + "/issue/ENG-12/words"
	wantReply(t, f.do(http.MethodGet, "/issues/text?name=ENG-12", ""), http.StatusUnauthorized, "linear_not_connected")
	wantReply(t, f.do(http.MethodGet, "", ""), http.StatusOK, `"linear":false`)
	f.connectLinear(t, there)
	wantReply(t, f.do(http.MethodGet, "", ""), http.StatusOK, `"linear":true`)
	for _, query := range []string{"name=ENG-12", "name=eng-12", "url=" + queryEscape(page), "url=" + queryEscape("https://linear.app/acme/issue/eng-12")} {
		rec := f.do(http.MethodGet, "/issues/text?"+query, "")
		wantReply(t, rec, http.StatusOK, "")
		got := decode[struct {
			About  store.About
			Prompt string
		}](t, rec)
		want := store.About{Kind: store.AboutIssue, Tracker: store.TrackerLinear, Source: "ENG", ID: "ENG-12", Title: "ENG-12 is wrong", URL: page}
		if got.About != want || !strings.HasPrefix(got.Prompt, "Resolve the issue ENG-12.") || !strings.Contains(got.Prompt, "\n> It has the wrong week.") {
			t.Errorf("%s is %+v", query, got)
		}
	}
	for query, code := range map[string]string{
		"name=ENG-13": "linear_not_found", "name=12": "issue_address_invalid", "": "issue_address_invalid",
		"url=" + queryEscape("https://linear.app/another/issue/ENG-12"): "issue_address_invalid",
	} {
		if rec := f.do(http.MethodGet, "/issues/text?"+query, ""); rec.Code < 400 || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%q: %d %s, want %s", query, rec.Code, rec.Body, code)
		}
	}
	f.h.SetLinear(nil)
	wantReply(t, f.do(http.MethodGet, "/issues/text?name=ENG-12", ""), http.StatusBadRequest, "issue_address_invalid")
}
