// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

// specWriter is the agent of the chats. It does one thing for each message.
type specWriter struct {
	executor.Backend
	mu    sync.Mutex
	does  []func(asked executor.Spec) finished
	asked []executor.Spec
}

func (a *specWriter) then(does func(asked executor.Spec) (reply string)) {
	a.does = append(a.does, func(asked executor.Spec) finished { return finished{reply: does(asked)} })
}

// thenFail has the agent end in an error after what it does.
func (a *specWriter) thenFail(does func(asked executor.Spec)) {
	a.does = append(a.does, func(asked executor.Spec) finished { does(asked); return finished{failed: true} })
}

func (a *specWriter) Launch(_ context.Context, asked executor.Spec) (executor.Handle, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, asked)
	does := a.does[0]
	a.does = a.does[1:]
	return does(asked), nil
}

// finished is an agent that has come to its end.
type finished struct {
	reply  string
	failed bool
}

func (f finished) Stdout() io.ReadCloser {
	return io.NopCloser(strings.NewReader(fmt.Sprintf(`{"type":"result","result":%q,"session_id":"s1","stop_reason":"end_turn","is_error":%t}`+"\n", f.reply, f.failed)))
}
func (finished) Stderr() io.ReadCloser { return io.NopCloser(strings.NewReader("")) }
func (finished) Wait() (int, error)    { return 0, nil }
func (finished) Kill() error           { return nil }

// planner is a server whose chats are answered by a specWriter.
type planner struct {
	*api
	agent *specWriter
}

func newPlanner(t *testing.T, folders ...string) planner {
	t.Helper()
	p := planner{newManagedAPI(t, folders...), &specWriter{}}
	p.agents.Backend = p.agent
	return p
}

// say sends a message and waits for the answer to it.
func (p planner) say(t *testing.T, body on) {
	t.Helper()
	wantReply(t, p.do(http.MethodPost, "/agent/messages", toJSON(t, body)), http.StatusAccepted, "")
	p.settle(t)
}

// seenSpec is what the plan says of a spec.
type seenSpec struct {
	Path      string `json:"path"`
	Workspace string `json:"workspace"`
	Spec      struct {
		Title     string   `json:"title"`
		Status    string   `json:"status"`
		Task      *string  `json:"dispatched_task_id"`
		DependsOn []string `json:"depends_on"`
	} `json:"spec"`
}

// plan returns the specs of the workspace by their path.
func (p planner) plan(t *testing.T) map[string]seenSpec {
	t.Helper()
	rec := p.do(http.MethodGet, "/specs/tree", "")
	wantReply(t, rec, http.StatusOK, "")
	all := map[string]seenSpec{}
	for _, node := range decode[struct{ Nodes []seenSpec }](t, rec).Nodes {
		all[node.Path] = node
	}
	return all
}

// text returns what the page of a spec shows.
func (p planner) text(t *testing.T, folder, path string) string {
	t.Helper()
	rec := p.do(http.MethodGet, "/explorer/file?"+url.Values{"workspace": {folder}, "spec": {path}}.Encode(), "")
	wantReply(t, rec, http.StatusOK, "")
	return rec.Body.String()
}

type specsAt struct {
	Folder string
	Dir    string
	Kept   int
	Found  bool
}

type seenWorkspace struct {
	ID      string
	SpecsAt map[string]specsAt `json:"specs_at"`
}

// kept returns where the specs of a folder are.
func (p planner) kept(t *testing.T, folder string) specsAt {
	t.Helper()
	rec := p.do(http.MethodGet, "/api/workspaces", "")
	wantReply(t, rec, http.StatusOK, "")
	for _, ws := range decode[struct{ Workspaces []seenWorkspace }](t, rec).Workspaces {
		if ws.ID == p.ws {
			return ws.SpecsAt[folder]
		}
	}
	t.Fatal("the workspace is not in the list")
	return specsAt{}
}

func (p planner) move(t *testing.T, folder, to string) (code int, body string) {
	t.Helper()
	rec := p.do(http.MethodPost, "/api/workspaces/"+p.ws+"/move-specs", toJSON(t, on{"repository": folder, "folder": to}))
	return rec.Code, rec.Body.String()
}

func write(t *testing.T, file, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	must(t, os.WriteFile(file, []byte(text), 0o644))
}

func replaceIn(t *testing.T, file, old, now string) {
	t.Helper()
	text, err := os.ReadFile(file)
	must(t, err)
	if !strings.Contains(string(text), old) {
		t.Errorf("%s has no %q", file, old)
	}
	must(t, os.WriteFile(file, []byte(strings.Replace(string(text), old, now, 1)), 0o644))
}

// TestSpecsInTheApp follows a spec of a repository that has none: a chat writes it, a task is made
// from it, a chat changes it, which is taken back, and it moves to the repository. The repository
// hears nothing of it before, and nothing is lost by the move.
func TestSpecsInTheApp(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	head := git(t, repo, "rev-parse", "HEAD")
	p := newPlanner(t, repo)
	const path, other = "specs/default/login.md", "specs/default/sessions.md"
	at := p.kept(t, repo)
	file := filepath.Join(at.Dir, "default", "login.md")
	untouched := func() {
		t.Helper()
		if got := git(t, repo, "rev-parse", "HEAD") + git(t, repo, "status", "--porcelain"); got != head {
			t.Errorf("the repository is not as it was: %s", got)
		}
	}

	// A chat makes the spec, and writes a second one that depends on it by the file's real place.
	p.agent.then(func(asked executor.Spec) string {
		if !slices.Contains(asked.Writable, at.Dir) || !strings.Contains(asked.Prompt, "[Focused spec: "+file+"]") || !strings.Contains(asked.Prompt, "The specs of "+repo+" are in "+at.Dir) {
			t.Errorf("the agent does not learn where the specs are: %v\n%s", asked.Writable, asked.Prompt)
		}
		replaceIn(t, file, "# Login\n", "# Login\n\nSign in with a key.\n")
		write(t, filepath.Join(at.Dir, "default", "sessions.md"), strings.Replace(
			strings.Replace(spectest.Validated, "depends_on: []", "depends_on:\n  - "+file, 1), "Test Spec", "Sessions", 2))
		return "Written."
	})
	p.say(t, on{"message": "/create Login"})
	specs := p.plan(t)
	if len(specs) != 2 || !slices.Equal(specs[other].Spec.DependsOn, []string{path}) {
		t.Fatalf("the plan is %+v", specs)
	}
	untouched()

	// A comment, and a task made from the spec.
	line := slices.Index(strings.Split(p.text(t, repo, path), "\n"), "Sign in with a key.") + 1
	threads := p.onFiles(t, http.MethodPost, "", on{"folder": repo, "path": path, "from": line, "to": line, "lines": "Sign in with a key.", "text": "Which key?"})
	if len(threads) != 1 || threads[0].From != line {
		t.Errorf("the comment is %+v, want it at line %d", threads, line)
	}
	for _, action := range []string{"validate", "dispatch"} {
		rec := p.do(http.MethodPost, "/specs/transition", toJSON(t, on{"action": action, "path": path, "paths": []string{path}}))
		if rec.Code >= http.StatusBadRequest {
			t.Fatalf("%s: %d %s", action, rec.Code, rec.Body)
		}
	}
	tasks := p.s.ListTasks(t.Context(), true)
	if len(tasks) != 1 || tasks[0].SpecSourcePath != path || !strings.Contains(tasks[0].Prompt, "Sign in with a key.") {
		t.Fatalf("the tasks are %+v", tasks)
	}

	// A chat changes it, and the change is taken back.
	p.agent.then(func(executor.Spec) string {
		replaceIn(t, file, "with a key", "with a password")
		return "Changed."
	})
	p.say(t, on{"message": "use a password", "focused_spec": path})
	if got := p.text(t, repo, path); !strings.Contains(got, "with a password") {
		t.Errorf("the spec is %q", got)
	}
	wantReply(t, p.do(http.MethodPost, "/agent/undo", ""), http.StatusOK, `"files_reverted"`)
	if got := p.text(t, repo, path); !strings.Contains(got, "with a key") {
		t.Errorf("after the undo the spec is %q", got)
	}
	untouched()

	// The move, twice.
	before := p.plan(t)
	for range 2 {
		if code, body := p.move(t, repo, "docs/specs"); code != http.StatusOK {
			t.Fatalf("the move ends with %d %s", code, body)
		}
	}
	if got := git(t, repo, "rev-list", "--count", head+"..HEAD"); got != "1" {
		t.Errorf("the repository has %s new commits, want 1", got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("not committed: %q", got)
	}
	if got := p.kept(t, repo); got.Folder != "docs/specs" || got.Kept != 0 {
		t.Errorf("the specs are at %+v", got)
	}
	if after := p.plan(t); !maps.EqualFunc(after, before, func(a, b seenSpec) bool { return a.Spec.Title == b.Spec.Title && a.Spec.Status == b.Spec.Status }) ||
		after[path].Spec.Task == nil || *after[path].Spec.Task != tasks[0].ID.String() || !slices.Equal(after[other].Spec.DependsOn, []string{path}) {
		t.Errorf("the plan is %+v, want %+v", after, before)
	}
	if threads := p.onFiles(t, http.MethodGet, "", nil); len(threads) != 1 || threads[0].From != line || threads[0].Path != path {
		t.Errorf("the comments are %+v", threads)
	}

	// The task is done, and says so where the spec is now.
	ws, _, err := p.m.WorkspaceByID(p.ws)
	must(t, err)
	core.SpecCompletionHook(func() []spec.Place { return p.m.SpecPlaces(ws.DataKey) }, nil)(tasks[0])
	if got := p.text(t, repo, path); !strings.Contains(got, "status: complete") {
		t.Errorf("the spec is %q", got)
	}
	p.agent.then(func(executor.Spec) string {
		replaceIn(t, filepath.Join(repo, "docs", "specs", "default", "login.md"), "with a key", "with a token")
		return "Changed."
	})
	p.say(t, on{"message": "use a token", "focused_spec": path})
	if got := git(t, repo, "show", "--name-only", "--format=", "HEAD"); !strings.HasPrefix(got, "docs/specs/default/login.md") {
		t.Errorf("the last commit has %q", got)
	}
}

// TestSpecsInTheApp_Refused holds what cannot be done with the specs that the app has.
func TestSpecsInTheApp_Refused(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	p := newPlanner(t, repo)
	p.agent.then(func(executor.Spec) string { return "Written." })
	p.say(t, on{"message": "/create Login"})
	for _, folder := range []string{"", ".", "../specs", "/tmp", ".git/specs", ".wallfacer", ".latere"} {
		if code, body := p.move(t, repo, folder); code != http.StatusUnprocessableEntity || !strings.Contains(body, `"specs_folder_invalid"`) {
			t.Errorf("the move to %q ends with %d %s", folder, code, body)
		}
	}
	write(t, filepath.Join(repo, "specs", "default", "login.md"), "another\n")
	if code, body := p.move(t, repo, "specs"); code != http.StatusConflict || !strings.Contains(body, `"files":["specs/default/login.md"]`) {
		t.Errorf("the move over a file ends with %d %s", code, body)
	}
	if got := p.kept(t, repo); got.Folder != "" || got.Kept != 1 || !got.Found {
		t.Errorf("the specs are at %+v, want them in the app beside a folder that was found", got)
	}
	wantReply(t, p.do(http.MethodPut, "/api/workspaces/"+p.ws, toJSON(t, on{"specs_of": on{repo: on{"folder": "design"}}})), http.StatusConflict, `"specs_in_app"`)
	wantReply(t, p.do(http.MethodPut, "/api/workspaces/"+p.ws, `{"specs":{"folder":"../design"}}`), http.StatusUnprocessableEntity, `"specs_folder_invalid"`)

	// An agent that is at work could write a spec after the move.
	started, done := make(chan struct{}), make(chan struct{})
	p.agent.then(func(executor.Spec) string {
		close(started)
		<-done
		return "Read."
	})
	wantReply(t, p.do(http.MethodPost, "/agent/messages", `{"message":"look at it"}`), http.StatusAccepted, "")
	<-started
	code, body := p.move(t, repo, "design")
	close(done)
	if code != http.StatusConflict || !strings.Contains(body, `"specs_chat_running"`) {
		t.Errorf("the move while an agent works ends with %d %s", code, body)
	}
	testwait.For(t, func() bool { code, _ = p.move(t, repo, "design"); return code == http.StatusOK })
}

// TestSpecsInTheApp_FileInTheFolder holds that the app shows its spec for a path only while the folder
// has no file there. One that leads out of the folder is refused, and the spec does not take its place.
func TestSpecsInTheApp_FileInTheFolder(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	p := newPlanner(t, repo)
	p.agent.then(func(executor.Spec) string { return "Written." })
	p.say(t, on{"message": "/create Login"})
	file := filepath.Join(repo, "specs", "default", "login.md")
	open := func() *httptest.ResponseRecorder {
		return p.do(http.MethodGet, "/explorer/file?"+url.Values{"workspace": {repo}, "path": {file}}.Encode(), "")
	}
	wantReply(t, open(), http.StatusOK, "# Login")

	outside := filepath.Join(t.TempDir(), "secret.md")
	write(t, outside, "secret\n")
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	if err := os.Symlink(outside, file); err != nil {
		t.Skip("symlinks not supported on this platform")
	}
	wantReply(t, open(), http.StatusBadRequest, `"file_outside_workspace"`)
}

// TestSpecsInTheApp_AgentFails holds that what an agent has written can be taken back although it
// has not come to its end.
func TestSpecsInTheApp_AgentFails(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	p := newPlanner(t, repo)
	const path = "specs/default/login.md"
	p.agent.then(func(executor.Spec) string { return "Written." })
	p.say(t, on{"message": "/create Login"})
	p.agent.thenFail(func(executor.Spec) {
		replaceIn(t, filepath.Join(p.kept(t, repo).Dir, "default", "login.md"), "# Login", "# Half")
	})
	p.say(t, on{"message": "change it", "focused_spec": path})
	if got := p.text(t, repo, path); !strings.Contains(got, "# Half") {
		t.Fatalf("the spec is %q", got)
	}
	wantReply(t, p.do(http.MethodPost, "/agent/undo", ""), http.StatusOK, `"files_reverted":["`+path+`"]`)
	if got := p.text(t, repo, path); !strings.Contains(got, "# Login") {
		t.Errorf("after the undo the spec is %q", got)
	}
}

// TestSpecsPlaces_SeveralWorkspaces holds that two workspaces see the same specs of a repository,
// in the app and after the move, and that a repository beside it is not concerned.
func TestSpecsPlaces_SeveralWorkspaces(t *testing.T) {
	t.Parallel()
	repo, other := newRepo(t), newRepo(t)
	write(t, filepath.Join(other, "specs", "local", "own.md"), spectest.Validated)
	p := newPlanner(t, repo, other)
	second, err := p.m.Create("Second", []string{repo}, "")
	must(t, err)
	beside := planner{&api{r: p.r, m: p.m, app: p.app, mux: p.mux, config: p.config, ws: second.ID}, p.agent}

	p.agent.then(func(executor.Spec) string {
		write(t, filepath.Join(p.kept(t, repo).Dir, "local", "login.md"), spectest.Validated)
		return "Written."
	})
	p.say(t, on{"message": "write a spec for the login"})
	if got := p.plan(t); got["specs/local/login.md"].Workspace != repo || got["specs/local/own.md"].Workspace != other {
		t.Fatalf("the plan is %+v", got)
	}
	if got := beside.plan(t); len(got) != 1 {
		t.Errorf("the second workspace sees %+v", got)
	}
	if code, body := p.move(t, repo, "design"); code != http.StatusOK {
		t.Fatalf("the move ends with %d %s", code, body)
	}
	third, err := p.m.Create("Third", []string{repo}, "")
	must(t, err)
	for _, ws := range []string{second.ID, third.ID} {
		beside.ws = ws
		if got := beside.plan(t); len(got) != 1 {
			t.Errorf("after the move the workspace %s sees %+v", ws, got)
		}
	}
	if got := p.kept(t, other); got.Folder != "specs" {
		t.Errorf("the specs of the other repository are at %+v", got)
	}
}

// TestSpecsPlaces_WorkspaceGoes holds that specs in the app go with the last workspace that has
// their repository, and not when a workspace only gives the repository away.
func TestSpecsPlaces_WorkspaceGoes(t *testing.T) {
	t.Parallel()
	repo, other := newRepo(t), t.TempDir()
	p := newPlanner(t, repo)
	p.agent.then(func(executor.Spec) string { return "Written." })
	p.say(t, on{"message": "/create Login"})
	folders := func(id string, folders ...string) {
		t.Helper()
		wantReply(t, p.do(http.MethodPut, "/api/workspaces/"+id, toJSON(t, on{"folders": folders})), http.StatusOK, "")
	}
	folders(p.ws, other)
	folders(p.ws, repo)
	if got := p.plan(t); len(got) != 1 {
		t.Errorf("when the repository is back, the plan is %+v", got)
	}
	second, err := p.m.Create("Second", []string{repo}, "")
	must(t, err)
	first := p.ws
	at := p.kept(t, repo)
	for i, id := range []string{first, second.ID} {
		wantReply(t, p.do(http.MethodDelete, "/api/workspaces/"+id, ""), http.StatusOK, "")
		if _, err := os.Stat(at.Dir); (err == nil) != (i == 0) {
			t.Errorf("after %d workspaces are deleted, looking at the specs says %v", i+1, err)
		}
	}
}

// TestSpecsPlaces_OlderData holds that a list of workspaces from before the choice opens with
// every spec where it was.
func TestSpecsPlaces_OlderData(t *testing.T) {
	t.Parallel()
	repo, config := newRepo(t), t.TempDir()
	write(t, filepath.Join(repo, "specs", "local", "own.md"), spectest.Validated)
	write(t, filepath.Join(config, "workspaces.json"), `[{"id":"one","name":"Old","folders":["`+filepath.ToSlash(repo)+`"],"data_key":"tasks","shipping":{}}]`)
	list, err := workspace.LoadGroups(config)
	must(t, err)
	m := workspace.NewManager(workspace.Config{Code: computer.New(), ConfigDir: config})
	if places := m.SpecPlaces(list[0].DataKey); len(places) != 1 || places[0].Dir != filepath.Join(repo, "specs") {
		t.Errorf("the specs are at %+v", places)
	}
}
