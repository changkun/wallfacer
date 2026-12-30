// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/edge"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// The tests in this package send requests through the server's own router and
// look at the answers, the stored tasks and their events. Nothing here depends
// on how a handler is built inside.

// waitLimit bounds every wait. It is only reached when something is wrong.
const waitLimit = testwait.Limit

// errDiskFull is what a brittleBackend returns once it fails.
var errDiskFull = errors.New("disk full")

// brittleBackend is a filesystem backend that can be made to fail, so a test
// can check what a request answers when the store cannot read or write.
type brittleBackend struct {
	*store.FilesystemBackend

	mu        sync.Mutex
	savesLeft int  // task saves that still succeed; negative means all of them
	failsOnce bool // saves succeed again after the first that failed
	blobReads bool
	blobs     bool
	events    bool
}

// failSavesAfter lets n more task saves succeed and fails every later one.
func (b *brittleBackend) failSavesAfter(n int) {
	b.mu.Lock()
	b.savesLeft, b.failsOnce = n, false
	b.mu.Unlock()
}

// failOneSaveAfter lets n more task saves succeed and fails the one after them.
func (b *brittleBackend) failOneSaveAfter(n int) {
	b.mu.Lock()
	b.savesLeft, b.failsOnce = n, true
	b.mu.Unlock()
}

// failBlobReads makes reading a task's files fail with something other than
// "not found".
func (b *brittleBackend) failBlobReads() {
	b.mu.Lock()
	b.blobReads = true
	b.mu.Unlock()
}

// failBlobWrites makes writing a task's files fail.
func (b *brittleBackend) failBlobWrites() {
	b.mu.Lock()
	b.blobs = true
	b.mu.Unlock()
}

// failEvents makes event writes fail.
func (b *brittleBackend) failEvents() {
	b.mu.Lock()
	b.events = true
	b.mu.Unlock()
}

func (b *brittleBackend) SaveTask(t *store.Task) error {
	b.mu.Lock()
	fail := b.savesLeft == 0
	if b.savesLeft > 0 || fail && b.failsOnce {
		b.savesLeft--
	}
	b.mu.Unlock()
	if fail {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveTask(t)
}

func (b *brittleBackend) ReadBlob(id uuid.UUID, key string) ([]byte, error) {
	if b.isSet(&b.blobReads) {
		return nil, errDiskFull
	}
	return b.FilesystemBackend.ReadBlob(id, key)
}

func (b *brittleBackend) SaveBlob(id uuid.UUID, key string, data []byte) error {
	if b.isSet(&b.blobs) {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveBlob(id, key, data)
}

func (b *brittleBackend) SaveEvent(id uuid.UUID, seq int, ev store.TaskEvent) error {
	if b.isSet(&b.events) {
		return errDiskFull
	}
	return b.FilesystemBackend.SaveEvent(id, seq, ev)
}

func (b *brittleBackend) isSet(flag *bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return *flag
}

// agentRun is what a stubRunner was asked to start for a task.
type agentRun struct{ prompt, session string }

// stubRunner records what it is asked to do and never starts an agent.
type stubRunner struct {
	*runnertest.MockRunner

	takeOutErr  error
	settleErr   error
	containers  []executor.Process
	circuitOpen atomic.Bool
	circuitTry  bool // open, with one launch allowed

	// onStop and onCleanup, when set, see the state in which the agents of a
	// task are stopped and its worktrees are removed.
	onStop, onCleanup func(uuid.UUID)
	onTakeOut         func(uuid.UUID) // when a task leaves the line of what lands
	onRun             func(uuid.UUID) // when an agent begins
	onTitle           func(uuid.UUID) // when a task gets a name
	onLook            func()          // when git is asked what a person has to look at

	handedOver []store.TaskStatus // how the tasks stood whose work was handed over

	workspaces *workspace.Manager // where the tasks are that it is asked to run

	definitions string // the folder with the person's agents and flows, or empty for the built-in ones only

	mu     sync.Mutex
	runs   map[uuid.UUID]agentRun
	synced map[uuid.UUID]bool // task to the session it was synced with
}

func newStubRunner() *stubRunner {
	return &stubRunner{
		MockRunner: &runnertest.MockRunner{On: harness.Computer{Binaries: runnertest.Programs()}},
		runs:       map[uuid.UUID]agentRun{},
		synced:     map[uuid.UUID]bool{},
	}
}

func (r *stubRunner) ToLookAt(ctx context.Context, task *store.Task) ([]look.File, error) {
	if r.onLook != nil {
		r.onLook()
	}
	return r.MockRunner.ToLookAt(ctx, task)
}

// RunBackground notes what the agent would be told at this moment: the messages
// that wait or, without any, what the task is.
func (r *stubRunner) RunBackground(id uuid.UUID) {
	var task *store.Task
	for _, open := range r.workspaces.Opened() {
		if open.Store.Knows(id) {
			task, _ = open.Store.GetTask(context.Background(), id)
		}
	}
	if task == nil {
		panic("no open workspace has the task " + id.String())
	}
	run := agentRun{prompt: task.Prompt}
	if messages := task.WaitingMessages(); len(messages) > 0 {
		run.prompt = messages[len(messages)-1].Said()
	}
	if task.SessionID != nil && !task.FreshStart {
		run.session = *task.SessionID
	}
	r.record(id, run)
	r.MockRunner.RunBackground(id)
	if r.onRun != nil {
		r.onRun(id)
	}
}

func (r *stubRunner) GenerateTitleBackground(id uuid.UUID, prompt string) {
	if r.onTitle != nil {
		r.onTitle(id)
	}
	r.MockRunner.GenerateTitleBackground(id, prompt)
}

func (r *stubRunner) record(id uuid.UUID, run agentRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs[id] = run
}

// run returns what was started for the task, and whether anything was.
func (r *stubRunner) run(id uuid.UUID) (agentRun, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[id]
	return run, ok
}

func (r *stubRunner) SyncWorktreesBackground(id uuid.UUID, _ store.TaskStatus, onDone ...func()) {
	r.mu.Lock()
	r.synced[id] = true
	r.mu.Unlock()
	for _, fn := range onDone {
		fn()
	}
}

// wasSynced reports whether a task was brought up to date.
func (r *stubRunner) wasSynced(id uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.synced[id]
}

func (r *stubRunner) StopAgents(id uuid.UUID) {
	if r.onStop != nil {
		r.onStop(id)
	}
	r.MockRunner.StopAgents(id)
}

func (r *stubRunner) CleanupWorktrees(id uuid.UUID, worktrees map[string]string, branch string) {
	if r.onCleanup != nil {
		r.onCleanup(id)
	}
	r.MockRunner.CleanupWorktrees(id, worktrees, branch)
}

func (r *stubRunner) TakeOut(ctx context.Context, id uuid.UUID) error {
	_ = r.MockRunner.TakeOut(ctx, id) // it never fails
	if r.onTakeOut != nil && r.takeOutErr == nil {
		r.onTakeOut(id)
	}
	return r.takeOutErr
}

// HandOver notes how the task stood.
func (r *stubRunner) HandOver(ctx context.Context, t *store.Task) (map[string]teamboard.Work, error) {
	r.handedOver = append(r.handedOver, t.Status)
	return r.MockRunner.HandOver(ctx, t)
}

func (r *stubRunner) Settle(ctx context.Context, s runner.BranchSync) (runner.Synced, error) {
	done, err := r.MockRunner.Settle(ctx, s)
	return done, cmp.Or(err, r.settleErr)
}

func (r *stubRunner) AgentsDir() string { return filepath.Join(r.definitions, "agents") }
func (r *stubRunner) FlowsDir() string  { return filepath.Join(r.definitions, "flows") }

func (r *stubRunner) AgentsRegistry() *agents.Registry {
	if r.definitions == "" {
		return r.MockRunner.AgentsRegistry()
	}
	found, err := agents.NewMergedRegistry(r.AgentsDir())
	if err != nil {
		panic(err)
	}
	return found
}

func (r *stubRunner) FlowsRegistry() *flow.Registry {
	if r.definitions == "" {
		return r.MockRunner.FlowsRegistry()
	}
	found, err := flow.NewMergedRegistry(r.FlowsDir())
	if err != nil {
		panic(err)
	}
	return found
}

func (r *stubRunner) ListProcesses() ([]executor.Process, error) { return r.containers, nil }

func (r *stubRunner) LaunchBreakerAllow() bool { return !r.circuitOpen.Load() }
func (r *stubRunner) LaunchBreakerOpen() bool  { return r.circuitOpen.Load() || r.circuitTry }

// started counts the agents and landings that were started.
func (r *stubRunner) started() int { return len(r.RunCalls()) + len(r.Landing()) }

// api is a server without a network: a handler behind the real router, a store
// that can be made to fail and a runner that starts nothing.
type api struct {
	stop func() // ends the automation, nil while there is none
	h    *handler.Handler
	mux  http.Handler
	s    *store.Store
	b    *brittleBackend
	r    *stubRunner
	user *auth.Identity // signed-in caller, if any
	m    *workspace.Manager
	ws   string // id of the workspace that the requests are about

	env    string // path of the settings file
	config string // folder of the workspace registry
}

// newAPI starts a server with a workspace of the given folders, or of an empty one.
func newAPI(t *testing.T, workspaces ...string) *api {
	t.Helper()
	if len(workspaces) == 0 {
		workspaces = []string{t.TempDir()}
	}
	return newAPIOf(t, workspaces)
}

// newAPIWithoutFolder starts a server with a workspace of which only the tasks
// are left.
func newAPIWithoutFolder(t *testing.T) *api {
	t.Helper()
	return newAPIOf(t, nil)
}

func newAPIOf(t *testing.T, workspaces []string) *api {
	t.Helper()
	fs, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &brittleBackend{FilesystemBackend: fs, savesLeft: -1}
	s, err := storetest.NewStore(t, b)
	if err != nil {
		t.Fatal(err)
	}
	a := buildAPI(t, s, workspaces)
	a.b = b
	return a
}

// newManagedAPI starts a server whose workspaces can be created, changed,
// opened and deleted. The first one has the given folders; without any there is
// none.
func newManagedAPI(t *testing.T, folders ...string) *api {
	t.Helper()
	a := &api{r: newStubRunner(), config: t.TempDir()}
	a.start(t, workspacetest.Manager(t, a.config))
	if len(folders) == 0 {
		return a
	}
	ws, err := a.m.Create("", folders, nil)
	must(t, err)
	a.ws = ws.ID
	a.openStore(t)
	return a
}

// openStore lets the test read and change the tasks of the workspace themselves.
func (a *api) openStore(t *testing.T) {
	t.Helper()
	opened, leave, err := a.m.Open(a.ws)
	must(t, err)
	t.Cleanup(leave)
	a.s = opened.Store
}

// restart stops a server of newManagedAPI and starts another one that finds what
// the first has left.
func (a *api) restart(t *testing.T) *api {
	t.Helper()
	if a.stop != nil {
		a.stop()
	}
	a.h.Close()
	a.settle(t)
	next := &api{r: newStubRunner(), config: a.config, user: a.user, ws: a.ws}
	next.start(t, workspacetest.Manager(t, a.config))
	return next
}

// automate starts the automation of the server until the test ends.
func (a *api) automate(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop) // before the work in the background is waited for
	a.stop = stop
	a.h.StartAutomation(ctx)
}

// hasRoomFor lets so many tasks run at once.
func (a *api) hasRoomFor(t *testing.T, tasks int) {
	t.Helper()
	must(t, os.WriteFile(a.env, fmt.Appendf(nil, "WALLFACER_MAX_PARALLEL=%d\n", tasks), 0o600))
}

func buildAPI(t *testing.T, s *store.Store, folders []string) *api {
	t.Helper()
	a := &api{s: s, ws: workspacetest.ID, r: newStubRunner(), config: t.TempDir()}
	a.start(t, workspacetest.One(t, a.config, s, folders...))
	return a
}

func (a *api) start(t *testing.T, workspaces *workspace.Manager) {
	t.Helper()
	a.m, a.r.workspaces = workspaces, workspaces
	a.env = filepath.Join(t.TempDir(), ".env")
	must(t, os.WriteFile(a.env, nil, 0o600))
	a.r.EnvFilePath = a.env
	a.h = handler.NewHandler(workspaces, a.r, a.config, nil)
	t.Cleanup(func() { // before the test's files are removed
		a.r.Previews().Close()
		a.h.Close()
		waittest.For(t, waitLimit, func() bool { return len(a.h.PendingBackground()) == 0 })
	})
	folder := t.TempDir()
	a.mux = edge.New(a.h, calendar.NewBook(folder, calendar.NewAccounts(folder, nil, nil))).Routes(metrics.NewRegistry(), edge.IndexViewData{}, fstest.MapFS{}, nil)
}

// settle waits until nothing works in the background any more. What looks once a second whether a
// note is still recorded does no work, and sees only then that it is not.
func (a *api) settle(t *testing.T) {
	t.Helper()
	works := func(name string) bool { return !strings.HasPrefix(name, "recording") } // two are "recording×2"
	waittest.For(t, waitLimit, func() bool { return !slices.ContainsFunc(a.h.PendingBackground(), works) })
}

// address returns the full path of a request. One that does not start with /api/
// is about the workspace a.ws, and an empty one is the workspace itself.
func (a *api) address(path string) string {
	if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/page/") {
		return path
	}
	org := "local"
	if a.user != nil {
		org = cmp.Or(a.user.OrgID, "personal")
	}
	return "/api/o/" + org + "/w/" + a.ws + path
}

// signIn has somebody send the requests from now on, who works for the
// organization that the workspaces belong to.
func (a *api) signIn(t *testing.T, sub, org string) {
	t.Helper()
	list, err := workspace.LoadGroups(a.config)
	must(t, err)
	for i := range list {
		list[i].OrgID = org
	}
	must(t, workspace.SaveGroups(a.config, list))
	a.user = &auth.Identity{Sub: sub, OrgID: org}
}

// do sends a request through the router, see address.
func (a *api) do(method, path, body string) *httptest.ResponseRecorder {
	return a.doUntil(context.Background(), method, path, body)
}

// doUntil is do for a page that is closed at the end of a context.
func (a *api) doUntil(ctx context.Context, method, path, body string) *httptest.ResponseRecorder {
	if a.user != nil {
		ctx = auth.WithIdentity(ctx, a.user)
	}
	req := httptest.NewRequestWithContext(ctx, method, a.address(path), strings.NewReader(body))
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

// post, get and patch send a request for a task: suffix follows the task's path.
func (a *api) post(id uuid.UUID, suffix, body string) *httptest.ResponseRecorder {
	return a.do(http.MethodPost, taskPath(id)+suffix, body)
}

func (a *api) get(id uuid.UUID, suffix string) *httptest.ResponseRecorder {
	return a.do(http.MethodGet, taskPath(id)+suffix, "")
}

func (a *api) patch(id uuid.UUID, body string) *httptest.ResponseRecorder {
	return a.do(http.MethodPatch, taskPath(id), body)
}

func taskPath(id uuid.UUID) string { return "/tasks/" + id.String() }

// seed creates a task and puts it into the given status. A non-empty session
// is stored on it together with a result.
func (a *api) seed(t *testing.T, status store.TaskStatus, session string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	task, err := a.s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "add a parser"})
	if err != nil {
		t.Fatal(err)
	}
	if session != "" {
		must(t, a.s.UpdateTaskResult(ctx, task.ID, "parser added", session, "end_turn", 1))
	}
	if status != store.TaskStatusBacklog {
		must(t, a.s.ForceUpdateTaskStatus(ctx, task.ID, status))
	}
	return task.ID
}

// checked is what the agent of a task shows for its work.
var checked = []evidence.Entry{{Says: "It parses", By: evidence.Output, Run: "tally parse", After: "ok"}}

// seedWith is seed for a task that has a worktree of repo at path, whose agent has checked its work.
func (a *api) seedWith(t *testing.T, status store.TaskStatus, session, repo, path string) uuid.UUID {
	t.Helper()
	id := a.seed(t, status, session)
	must(t, a.s.KeepEvidence(t.Context(), id, checked, nil))
	must(t, a.s.UpdateTaskWorktrees(context.Background(), id, map[string]string{repo: path}, "task/x"))
	return id
}

// task reads a task that has to exist.
func (a *api) task(t *testing.T, id uuid.UUID) *store.Task {
	t.Helper()
	task, err := a.s.GetTask(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

// hasEvent reports whether the task has an event of the type that contains text.
func (a *api) hasEvent(t *testing.T, id uuid.UUID, typ store.EventType, text string) bool {
	t.Helper()
	events, err := a.s.GetEvents(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if ev.EventType == typ && strings.Contains(string(ev.Data), text) {
			return true
		}
	}
	return false
}

// reviewed has agents review the work of a waiting task, and come to an outcome.
func (a *api) reviewed(t *testing.T, id uuid.UUID, how hooks.Outcome) {
	t.Helper()
	must(t, endReview(t.Context(), a.s, a.task(t, id), how))
}

func endReview(ctx context.Context, s *store.Store, task *store.Task, how hooks.Outcome) error {
	run, err := s.BeginHook(ctx, task.ID, store.HookRun{Name: "Review", Kind: hooks.Review, Moment: hooks.Landing, Of: string(hooks.Review), Method: hooks.OneReviewer})
	return errors.Join(err, s.EndHook(ctx, task.ID, run, store.HookEnd{Outcome: how, Answers: []store.HookAnswer{{Turn: task.Turns, Outcome: how}}}))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// wantReply checks the status code and that the body contains text.
func wantReply(t *testing.T, rec *httptest.ResponseRecorder, code int, text string) {
	t.Helper()
	if rec.Code != code || !strings.Contains(rec.Body.String(), text) {
		t.Fatalf("answer = %d %q, want %d with %q", rec.Code, rec.Body, code, text)
	}
}

// decode reads a JSON answer.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v, jsonopt.Read); err != nil {
		t.Fatalf("answer %q: %v", rec.Body, err)
	}
	return v
}

// git runs a git command in dir and returns its trimmed output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitCommand(dir, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitCommand(dir string, args ...string) *exec.Cmd {
	return exec.Command("git", append([]string{"-C", dir}, args...)...)
}

// newRepo creates a git repository with one commit of file.txt on main.
func newRepo(t *testing.T) string {
	t.Helper()
	return testrepo.New(t, "file.txt", "initial\n")
}

// newClone creates a repository whose main branch follows the one of the
// origin next to it.
func newClone(t *testing.T) (repo, origin string) {
	t.Helper()
	repo = newRepo(t)
	return repo, testrepo.Publish(t, repo)
}

// waitForClock returns once the clock shows a later time than before: two
// things made one after the other can otherwise carry the same time.
func waitForClock(t *testing.T) {
	t.Helper()
	start := time.Now().Round(0)
	waittest.For(t, waitLimit, func() bool { return time.Now().Round(0).After(start) })
}

// setIdentity names the author of the commits made in dir.
func setIdentity(t *testing.T, dir string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = f.WriteString("[user]\n\temail = test@example.com\n\tname = Test\n[core]\n\tautocrlf = false\n")
	must(t, errors.Join(err, f.Close()))
}

// commitFile writes a file and commits it.
func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", "write "+name)
}

// addWorktree adds a worktree of repo on a new branch and returns its path.
func addWorktree(t *testing.T, repo, branch string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wt")
	git(t, repo, "worktree", "add", "-q", "-b", branch, path)
	return path
}

// toJSON encodes a request body.
func toJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func queryEscape(s string) string { return url.QueryEscape(s) }
