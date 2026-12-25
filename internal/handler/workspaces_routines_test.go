// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

type workspaceReply struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Folders []string `json:"folders"`
	Active  bool     `json:"active"`
}

func (a *api) createWorkspace(t *testing.T, name string, folders ...string) workspaceReply {
	t.Helper()
	rec := a.do(http.MethodPost, "/api/workspaces", toJSON(t, map[string]any{"name": name, "folders": folders}))
	wantReply(t, rec, http.StatusCreated, "")
	return decode[workspaceReply](t, rec)
}

func TestWorkspaceRequest_Refusals(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := t.TempDir()
	ws := a.createWorkspace(t, "tools", folder)
	missing := filepath.Join(folder, "missing")
	one := "/api/workspaces/" + ws.ID
	cases := []struct {
		name, method, path, body string
		code                     int
		text                     string
	}{
		{"new one without folders", http.MethodPost, "/api/workspaces", `{"name":"x"}`, http.StatusBadRequest, `"workspace_without_folder"`},
		{"new one on a missing folder", http.MethodPost, "/api/workspaces", toJSON(t, map[string]any{"folders": []string{missing}}), http.StatusBadRequest, `"folder_not_found"`},
		{"new one with a broken body", http.MethodPost, "/api/workspaces", `{`, http.StatusBadRequest, `"invalid_body"`},
		{"move to a missing folder", http.MethodPut, one, toJSON(t, map[string]any{"folders": []string{missing}}), http.StatusBadRequest, `"folder_not_found"`},
		{"change with a broken body", http.MethodPut, one, `{`, http.StatusBadRequest, `"invalid_body"`},
		{"change of an unknown one", http.MethodPut, "/api/workspaces/none", `{"name":"x"}`, http.StatusNotFound, `"workspace_not_found"`},
		{"opening an unknown one", http.MethodPost, "/api/workspaces/none/activate", "", http.StatusNotFound, `"workspace_not_found"`},
		{"deleting an unknown one", http.MethodDelete, "/api/workspaces/none", "", http.StatusNotFound, `"workspace_not_found"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantReply(t, a.do(tc.method, tc.path, tc.body), tc.code, tc.text)
		})
	}
	rec := a.do(http.MethodPut, one, `{}`)
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[workspaceReply](t, rec); got.Name != "tools" || len(got.Folders) != 1 {
		t.Errorf("the workspace changed to %+v", got)
	}
}

// A workspace whose folder has disappeared cannot be opened, and the one that
// is open stays open.
func TestWorkspaceRequest_OpeningOneWhoseFolderIsGone(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	folder := filepath.Join(t.TempDir(), "gone")
	must(t, os.Mkdir(folder, 0o700))
	ws := a.createWorkspace(t, "gone", folder)
	must(t, os.Remove(folder))

	type registry struct {
		Active string `json:"active_id"`
	}
	before := decode[registry](t, a.do(http.MethodGet, "/api/workspaces", "")).Active
	wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+ws.ID+"/activate", ""), http.StatusBadRequest, `"workspace_folder_invalid"`)
	if after := decode[registry](t, a.do(http.MethodGet, "/api/workspaces", "")).Active; after != before || before == "" {
		t.Errorf("active workspace = %q, was %q", after, before)
	}
}

// A folder is opened by its path. The second time it is the same workspace, and
// what is wrong with a path is said in the answer.
func TestWorkspaceRequest_OpenFolder(t *testing.T) {
	home := home(t)
	project, file := filepath.Join(home, "project"), filepath.Join(home, "notes.txt")
	must(t, os.Mkdir(project, 0o700))
	must(t, os.WriteFile(file, nil, 0o600))
	a := newManagedAPI(t, t.TempDir())
	open := func(path string) *httptest.ResponseRecorder {
		return a.do(http.MethodPost, "/api/workspaces/open", toJSON(t, map[string]string{"path": path}))
	}
	type config struct {
		ID      string   `json:"workspace_id"`
		Folders []string `json:"workspaces"`
	}
	type registry struct {
		Workspaces []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			OpenedAt string `json:"opened_at"`
		} `json:"workspaces"`
	}

	rec := open("~/project")
	wantReply(t, rec, http.StatusOK, "")
	first := decode[config](t, rec)
	if first.ID == "" || !slices.Equal(first.Folders, []string{project}) {
		t.Fatalf("open now = %+v, want a workspace with %s", first, project)
	}
	a.createWorkspace(t, "another", t.TempDir())
	rec = open(project + string(filepath.Separator))
	wantReply(t, rec, http.StatusOK, "")
	if again := decode[config](t, rec); again.ID != first.ID {
		t.Errorf("the folder was opened as %s first and as %s again", first.ID, again.ID)
	}

	for path, code := range map[string]string{
		filepath.Join(home, "missing"): "folder_not_found",
		"~/missing":                    "folder_not_found",
		file:                           "folder_is_file",
		"project":                      "folder_path_invalid",
		"~somebody/project":            "folder_path_invalid",
		"":                             "workspace_without_folder",
	} {
		wantReply(t, open(path), http.StatusBadRequest, `"code":"`+code+`"`)
	}

	list := decode[registry](t, a.do(http.MethodGet, "/api/workspaces", "")).Workspaces
	if len(list) != 3 {
		t.Fatalf("workspaces = %+v, want the first, the project and another", list)
	}
	if got := list[0]; got.ID != first.ID || got.Name != "project" || got.OpenedAt == "" {
		t.Errorf("first in the list = %+v, want the project that was opened last", got)
	}
	if got := list[2]; got.Name != "another" || got.OpenedAt != "" {
		t.Errorf("last in the list = %+v, want the one that was never opened", got)
	}
}

// The settings take a path the same way.
func TestWorkspaceRequest_AddFolderFromHome(t *testing.T) {
	home, folder := home(t), filepath.Join(t.TempDir(), "tools")
	must(t, os.Mkdir(folder, 0o700))
	must(t, os.Mkdir(filepath.Join(home, "lib"), 0o700))
	a := newManagedAPI(t, t.TempDir())
	ws := a.createWorkspace(t, "tools", folder)
	rec := a.do(http.MethodPut, "/api/workspaces/"+ws.ID, toJSON(t, map[string]any{"folders": []string{folder, "~/lib"}}))
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[workspaceReply](t, rec).Folders; !slices.Contains(got, filepath.Join(home, "lib")) || len(got) != 2 {
		t.Errorf("folders = %v, want %s and the lib of the home folder", got, folder)
	}
	// A folder that has disappeared since is not blamed on the path just typed.
	must(t, os.Remove(folder))
	rec = a.do(http.MethodPut, "/api/workspaces/"+ws.ID, toJSON(t, map[string]any{"folders": []string{folder, home}}))
	wantReply(t, rec, http.StatusBadRequest, `"workspace_folder_invalid"`)
}

// Another person's workspace answers like one that does not exist.
func TestWorkspaceRequest_OthersWorkspacesAreHidden(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.user = &authkit.Identity{Sub: "alice", OrgID: "acme"}
	ws := a.createWorkspace(t, "private", t.TempDir())
	a.user = &authkit.Identity{Sub: "bob", OrgID: "globex"}
	wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+ws.ID+"/activate", ""), http.StatusNotFound, `"workspace_not_found"`)
	wantReply(t, a.do(http.MethodDelete, "/api/workspaces/"+ws.ID, ""), http.StatusNotFound, `"workspace_not_found"`)
	a.user = &authkit.Identity{Sub: "alice", OrgID: "acme"}
	wantReply(t, a.do(http.MethodGet, "/api/workspaces", ""), http.StatusOK, ws.ID)
}

// home makes a folder the user's home, where the folder picker opens.
func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	return dir
}

// Folders are made and renamed where the picker opens and in the folders of
// workspaces, and nowhere else.
func TestWorkspaceRequest_FoldersOutOfReach(t *testing.T) {
	home, elsewhere := home(t), t.TempDir()
	member := filepath.Join(t.TempDir(), "member")
	for _, dir := range []string{
		filepath.Join(home, "code"), filepath.Join(elsewhere, "etc"), filepath.Join(member, "sub"),
	} {
		must(t, os.MkdirAll(dir, 0o700))
	}
	a := newManagedAPI(t, t.TempDir())
	a.createWorkspace(t, "other", member)
	request := func(kind, path, name string) *httptest.ResponseRecorder {
		return a.do(http.MethodPost, "/api/workspaces/"+kind, toJSON(t, map[string]string{"path": path, "name": name}))
	}

	refused := []struct{ kind, path string }{
		{"mkdir", elsewhere},
		{"mkdir", filepath.Join(home, "..")},
		{"rename", filepath.Join(elsewhere, "etc")},
		{"rename", home},
	}
	if runtime.GOOS != "windows" { // making a link needs a privilege there
		must(t, os.Symlink(elsewhere, filepath.Join(home, "link")))
		refused = append(refused, struct{ kind, path string }{"mkdir", filepath.Join(home, "link")},
			struct{ kind, path string }{"rename", filepath.Join(home, "link", "etc")})
	}
	for _, tc := range refused {
		wantReply(t, request(tc.kind, tc.path, "x"), http.StatusForbidden, `"code":"workspace_folder_out_of_reach"`)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "etc")); err != nil {
		t.Errorf("a refused request moved the folder: %v", err)
	}

	wantReply(t, request("mkdir", filepath.Join(home, "code"), "new"), http.StatusCreated, "")
	wantReply(t, request("rename", filepath.Join(home, "code"), "src"), http.StatusOK, "")
	wantReply(t, request("mkdir", member, "new"), http.StatusCreated, "")
	wantReply(t, request("rename", filepath.Join(member, "sub"), "renamed"), http.StatusOK, "")
}

func TestWorkspaceRequest_FoldersThatCannotBeUsed(t *testing.T) {
	folder := home(t)
	must(t, os.Mkdir(filepath.Join(folder, "code"), 0o700))
	must(t, os.Mkdir(filepath.Join(folder, "taken"), 0o700))
	a := newAPI(t)
	code := filepath.Join(folder, "code")
	missing := filepath.Join(folder, "missing")
	for _, tc := range []struct {
		kind, path, name string
		status           int
		code             string
	}{
		{"browse", "relative", "", http.StatusBadRequest, "folder_path_invalid"},
		{"browse", missing, "", http.StatusBadRequest, "folder_not_found"},
		{"mkdir", "relative", "x", http.StatusBadRequest, "folder_path_invalid"},
		{"mkdir", missing, "x", http.StatusBadRequest, "folder_not_found"},
		{"mkdir", folder, "taken", http.StatusConflict, "folder_exists"},
		{"rename", "relative", "x", http.StatusBadRequest, "folder_path_invalid"},
		{"rename", missing, "x", http.StatusBadRequest, "folder_not_found"},
		{"rename", code, "taken", http.StatusConflict, "folder_exists"},
		{"mkdir", folder, "", http.StatusBadRequest, "folder_name_invalid"},
		{"mkdir", folder, "..", http.StatusBadRequest, "folder_name_invalid"},
		{"mkdir", folder, "a/b", http.StatusBadRequest, "folder_name_invalid"},
		{"mkdir", folder, `a\b`, http.StatusBadRequest, "folder_name_invalid"},
		{"rename", code, "../escape", http.StatusBadRequest, "folder_name_invalid"},
		{"rename", code, `..\escape`, http.StatusBadRequest, "folder_name_invalid"},
	} {
		var rec *httptest.ResponseRecorder
		if tc.kind == "browse" {
			rec = a.do(http.MethodGet, "/api/workspaces/browse?path="+url.QueryEscape(tc.path), "")
		} else {
			rec = a.do(http.MethodPost, "/api/workspaces/"+tc.kind, toJSON(t, map[string]string{"path": tc.path, "name": tc.name}))
		}
		wantReply(t, rec, tc.status, `"code":"`+tc.code+`"`)
	}
}

func TestWorkspaceRequest_ChangesThatCannotBeStored(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	file := filepath.Join(a.config, "workspaces.json")
	must(t, os.Rename(file, file+".aside"))
	must(t, os.Mkdir(file, 0o700)) // a folder in its place can be neither read nor replaced
	wantReply(t, a.do(http.MethodGet, "/api/workspaces", ""), http.StatusInternalServerError, `"code":"workspace_not_read"`)
	body := toJSON(t, map[string]any{"name": "x", "folders": []string{t.TempDir()}})
	wantReply(t, a.do(http.MethodPost, "/api/workspaces", body), http.StatusInternalServerError, `"code":"workspace_not_saved"`)
	must(t, os.Remove(file))
	must(t, os.Rename(file+".aside", file))
	wantReply(t, a.do(http.MethodPost, "/api/workspaces", body), http.StatusCreated, "")
}

type routineReply struct {
	ID       string     `json:"id"`
	Prompt   string     `json:"prompt"`
	Interval int        `json:"routine_interval_seconds"`
	Enabled  bool       `json:"routine_enabled"`
	NextRun  *time.Time `json:"routine_next_run"`
}

func (a *api) routines(t *testing.T) []routineReply {
	t.Helper()
	rec := a.do(http.MethodGet, "/api/routines", "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct {
		Routines []routineReply `json:"routines"`
	}](t, rec).Routines
}

// The scheduler shows when a routine runs next, and stops showing it once the
// routine is switched off.
func TestRoutineRequest_ScheduleFollowsTheSwitch(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop) // before the test's goroutines are waited for
	a.h.StartRoutineEngine(ctx)

	for _, body := range []string{
		`{"prompt":"check links","interval_minutes":30}`,
		`{"prompt":"tidy up","interval_minutes":60,"enabled":false}`,
	} {
		wantReply(t, a.do(http.MethodPost, "/api/routines", body), http.StatusCreated, "")
		waitForClock(t)
	}
	waittest.For(t, waitLimit, func() bool { return a.routines(t)[0].NextRun != nil })
	list := a.routines(t)
	if len(list) != 2 || list[0].Prompt != "check links" || list[1].Prompt != "tidy up" {
		t.Fatalf("routines = %+v, want the oldest first", list)
	}
	if next := time.Until(*list[0].NextRun); next < 25*time.Minute || next > 30*time.Minute {
		t.Errorf("next run in %v, want about 30 minutes", next)
	}
	if list[1].Enabled || list[1].NextRun != nil {
		t.Errorf("a routine created switched off = %+v", list[1])
	}

	wantReply(t, a.do(http.MethodPatch, "/api/routines/"+list[0].ID+"/schedule", `{"enabled":false}`), http.StatusOK, `"routine_enabled":false`)
	waittest.For(t, waitLimit, func() bool { return a.routines(t)[0].NextRun == nil })
}

// A routine runs an interval after its last run, however often the server was
// started since. One whose time has passed runs at once, and only once.
func TestRoutineRequest_ScheduleSurvivesARestart(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	routine := func(prompt string, last time.Time, enabled bool) uuid.UUID {
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
			Prompt: prompt, Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: enabled,
		})
		must(t, err)
		must(t, a.s.UpdateRoutineLastFiredAt(t.Context(), task.ID, &last))
		return task.ID
	}
	waiting := time.Now().Add(-40 * time.Minute)
	routine("not yet", waiting, true)
	overdue := routine("overdue", time.Now().Add(-26*time.Hour), true)
	routine("switched off", time.Now().Add(-26*time.Hour), false)

	next := func(prompt string) *time.Time {
		for _, r := range a.routines(t) {
			if r.Prompt == prompt {
				return r.NextRun
			}
		}
		return nil
	}
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	a.h.StartRoutineEngine(ctx)

	waittest.For(t, waitLimit, func() bool { return a.r.started() > 0 && next("not yet") != nil })
	if got, want := *next("not yet"), waiting.Add(time.Hour); got.Sub(want).Abs() > time.Second {
		t.Errorf("next run at %v, want an hour after the last one, %v", got, want)
	}
	waittest.For(t, waitLimit, func() bool {
		last, at := a.task(t, overdue).RoutineLastFiredAt, next("overdue")
		return at != nil && at.Sub(last.Add(time.Hour)).Abs() < time.Second && time.Until(*at) > 50*time.Minute
	})
	stop()
	a.settle(t)
	if n := a.r.started(); n != 1 {
		t.Errorf("%d tasks were started, want one, of the overdue routine", n)
	}
	if next("switched off") != nil {
		t.Error("a routine that is switched off has a next run")
	}
}

// Running a routine now starts a task with its prompt.
func TestRoutineRequest_RunNow(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	a.h.StartRoutineEngine(ctx)
	rec := a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","interval_minutes":30,"tags":["docs"]}`)
	wantReply(t, rec, http.StatusCreated, "")
	id := decode[routineReply](t, rec).ID
	waittest.For(t, waitLimit, func() bool { return a.routines(t)[0].NextRun != nil })

	wantReply(t, a.do(http.MethodPost, "/api/routines/"+id+"/trigger", ""), http.StatusAccepted, `"queued":true`)
	waittest.For(t, waitLimit, func() bool { return a.r.started() == 1 })
	stop()
	a.settle(t)
	tasks, err := a.s.ListTasksByStatus(t.Context(), store.TaskStatusInProgress)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks in progress = %v (%v), want one", tasks, err)
	}
	if !slices.Contains(tasks[0].Tags, "docs") || !slices.Contains(tasks[0].Tags, "spawned-by:"+id) {
		t.Errorf("tags = %v, want the routine's and its origin", tasks[0].Tags)
	}
	if run, _ := a.r.run(tasks[0].ID); run.prompt != "check links" {
		t.Errorf("the agent was told %q", run.prompt)
	}
}

// A routine keeps what it was created with and gives it to its tasks.
func TestRoutineRequest_SettingsReachTheTasks(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	const settings = `"title":"Links","criteria":"none is broken","model":"opus","sandbox":"claude",` +
		`"max_cost_usd":3,"max_input_tokens":2000,"timeout":15`
	rec := a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","interval_minutes":30,"flow":"x",`+settings+`}`)
	wantReply(t, rec, http.StatusBadRequest, `"invalid_body"`)
	rec = a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","interval_minutes":30,`+settings+`}`)
	wantReply(t, rec, http.StatusCreated, "")
	id := decode[routineReply](t, rec).ID
	list := a.do(http.MethodGet, "/api/routines", "").Body.String()
	for field := range strings.SplitSeq(settings, ",") {
		if !strings.Contains(rec.Body.String(), field) || !strings.Contains(list, field) {
			t.Errorf("%s is missing in the answers:\n%s\n%s", field, rec.Body.String(), list)
		}
	}

	wantReply(t, a.do(http.MethodPost, "/api/routines/"+id+"/trigger", ""), http.StatusAccepted, "")
	waittest.For(t, waitLimit, func() bool { return a.r.started() == 1 })
	a.settle(t)
	tasks, err := a.s.ListTasksByStatus(t.Context(), store.TaskStatusInProgress)
	must(t, err)
	got := tasks[0]
	if got.Title != "Links" || got.Criteria != "none is broken" || got.ModelOverride == nil || *got.ModelOverride != "opus" ||
		got.Sandbox != harness.Claude || got.MaxCostUSD != 3 || got.MaxInputTokens != 2000 || got.Timeout != 15 {
		t.Errorf("the task is %+v, want the settings of the routine", got)
	}

	for _, body := range []string{`"timeout":-5`, `"max_cost_usd":-1`, `"sandbox":"none"`} {
		wantReply(t, a.do(http.MethodPost, "/api/routines", `{"prompt":"x","interval_minutes":30,`+body+`}`),
			http.StatusUnprocessableEntity, `"task_`)
	}
}

// What a routine gives its tasks can be changed, and the rest stays as it was.
func TestRoutineRequest_Change(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	rec := a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","criteria":"all answer","interval_minutes":30}`)
	wantReply(t, rec, http.StatusCreated, "")
	path := "/api/routines/" + decode[routineReply](t, rec).ID

	rec = a.do(http.MethodPatch, path, `{"title":" Links ","prompt":"check all links","timeout":20,"max_cost_usd":3}`)
	wantReply(t, rec, http.StatusOK, `"title":"Links"`)
	got := decode[store.Task](t, rec)
	if got.Prompt != "check all links" || got.Criteria != "all answer" || got.Timeout != 20 || got.MaxCostUSD != 3 || got.RoutineIntervalSeconds != 1800 {
		t.Errorf("routine = %+v, want the four changes and the rest as before", got)
	}

	for body, code := range map[string]string{
		`{"prompt":" "}`:          "routine_prompt_missing",
		`{"timeout":-1}`:          "task_setting_out_of_range",
		`{"interval_minutes":10}`: "invalid_body",
	} {
		rec := a.do(http.MethodPatch, path, body)
		if rec.Code/100 != 4 || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%s: answer = %d %s, want %s", body, rec.Code, rec.Body, code)
		}
	}
	if r := a.routines(t)[0]; r.Prompt != "check all links" || r.Interval != 1800 {
		t.Errorf("a refused change was kept: %+v", r)
	}
}

func TestRoutineRequest_Refusals(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ordinary := a.seed(t, store.TaskStatusBacklog, "").String()
	wantReply(t, a.do(http.MethodPost, "/api/routines/"+ordinary+"/trigger", ""), http.StatusUnprocessableEntity, `"routine_expected"`)
	wantReply(t, a.do(http.MethodPost, "/api/routines", `{`), http.StatusBadRequest, "")
	rec := a.do(http.MethodPost, "/api/routines", `{"prompt":"x","interval_minutes":30}`)
	wantReply(t, rec, http.StatusCreated, "")
	wantReply(t, a.do(http.MethodPatch, "/api/routines/"+decode[routineReply](t, rec).ID+"/schedule", `{`), http.StatusBadRequest, `"invalid_body"`)
	wantReply(t, a.do(http.MethodPatch, "/api/routines/none/schedule", `{}`), http.StatusBadRequest, "")
	wantReply(t, a.do(http.MethodPost, "/api/routines/none/trigger", ""), http.StatusBadRequest, "")
}

func TestRoutineRequest_StoreFailures(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	rec := a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","interval_minutes":30}`)
	wantReply(t, rec, http.StatusCreated, "")
	schedule := "/api/routines/" + decode[routineReply](t, rec).ID + "/schedule"
	a.b.failSavesAfter(0)
	for method, path := range map[string]string{http.MethodPost: "/api/routines", http.MethodPatch: schedule} {
		body := `{"interval_minutes":45}`
		if method == http.MethodPost {
			body = `{"prompt":"x","interval_minutes":45}`
		}
		wantReply(t, a.do(method, path, body), http.StatusInternalServerError, `"routine_not_saved"`)
	}
	wantReply(t, a.do(http.MethodPatch, schedule, `{"enabled":false}`), http.StatusInternalServerError, `"routine_not_saved"`)
}

// The scheduler follows the workspace that is opened: a routine added there
// gets its next run.
func TestRoutineRequest_ScheduleFollowsTheOpenWorkspace(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	a.h.StartRoutineEngine(ctx)
	// A task of the first workspace is no longer listed once the second is open.
	a.seed(t, store.TaskStatusBacklog, "")
	ws := a.createWorkspace(t, "second", t.TempDir())
	wantReply(t, a.do(http.MethodPost, "/api/workspaces/"+ws.ID+"/activate", ""), http.StatusOK, ws.ID)
	waittest.For(t, waitLimit, func() bool {
		return !strings.Contains(a.do(http.MethodGet, "/api/tasks", "").Body.String(), "add a parser")
	})
	wantReply(t, a.do(http.MethodPost, "/api/routines", `{"prompt":"check links","interval_minutes":30}`), http.StatusCreated, "")
	waittest.For(t, waitLimit, func() bool { return a.routines(t)[0].NextRun != nil })
}

// A workspace's own parallel limit holds from the moment it is set, and stays
// with the workspace when its folders change.
func TestWorkspaceRequest_ParallelLimitHoldsAtOnce(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newManagedAPI(t, folder)
	one := "/api/workspaces/" + a.activeWorkspace(t)
	start := func(want int) {
		t.Helper()
		id := a.seed(t, store.TaskStatusBacklog, "")
		wantReply(t, a.patch(id, `{"status":"in_progress"}`), want, "")
	}
	wantReply(t, a.do(http.MethodPut, "/api/env", `{"max_parallel_tasks":1}`), http.StatusNoContent, "")
	start(http.StatusOK)
	start(http.StatusConflict)
	wantReply(t, a.do(http.MethodPut, one, `{"max_parallel":2}`), http.StatusOK, "")
	start(http.StatusOK)
	start(http.StatusConflict)
	folders := toJSON(t, map[string]any{"folders": []string{folder, t.TempDir()}, "max_parallel": 3})
	wantReply(t, a.do(http.MethodPut, one, folders), http.StatusOK, "")
	start(http.StatusOK)
	start(http.StatusConflict)
}
