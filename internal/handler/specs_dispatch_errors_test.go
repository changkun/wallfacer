// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// unparseableSpec is a document whose frontmatter is not valid YAML.
const unparseableSpec = "---\nstatus: [\n---\n"

// dispatchFixture is a handler with one workspace whose runner only records
// what it is asked to run.
type dispatchFixture struct {
	h      *Board
	store  *store.Store
	runner *runnertest.MockRunner
	ws     string
}

func newDispatchFixture(t *testing.T) *dispatchFixture {
	t.Helper()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return newDispatchFixtureWithStore(t, s)
}

func newDispatchFixtureWithStore(t *testing.T, s *store.Store) *dispatchFixture {
	t.Helper()
	f := &dispatchFixture{store: s, runner: &runnertest.MockRunner{}, ws: t.TempDir()}
	f.h = newHandler(t, s, f.runner, t.TempDir(), []string{f.ws}, nil)
	return f
}

// post sends a dispatch or undispatch request for the given specs.
func (f *dispatchFixture) post(t *testing.T, action string, run bool, paths ...string) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{"action": action, "paths": paths}
	if run {
		body["run"] = true
	}
	return doSpecTransition(t, f.h, body)
}

// dispatch sends a dispatch request the server must accept.
func (f *dispatchFixture) dispatch(t *testing.T, run bool, paths ...string) dispatchResponse {
	t.Helper()
	rec := f.post(t, "dispatch", run, paths...)
	wantResponse(t, rec, http.StatusCreated, "")
	return decodeResponse[dispatchResponse](t, rec)
}

// tasks returns the tasks on the board.
func (f *dispatchFixture) tasks(t *testing.T) []store.Task {
	t.Helper()
	tasks := f.store.ListTasks(t.Context(), true)
	return tasks
}

// assertNoTasks checks that there is no task on the board or in the trash.
func (f *dispatchFixture) assertNoTasks(t *testing.T) {
	t.Helper()
	if tasks := f.tasks(t); len(tasks) != 0 {
		t.Errorf("%d tasks are on the board, want none", len(tasks))
	}
	if deleted, err := f.store.ListDeletedTasks(t.Context()); err != nil || len(deleted) != 0 {
		t.Errorf("%d tasks are in the trash (%v), want none", len(deleted), err)
	}
}

// assertNothingDispatched checks that the board is empty and that the specs are
// validated and linked to no task.
func (f *dispatchFixture) assertNothingDispatched(t *testing.T, specs ...string) {
	t.Helper()
	f.assertNoTasks(t)
	for _, rel := range specs {
		if s := readSpec(t, f.ws, rel); s.DispatchedTaskID != nil || s.Status != spec.StatusValidated {
			t.Errorf("%s has status %q and task %v, want it validated and unlinked", rel, s.Status, s.DispatchedTaskID)
		}
	}
}

// readSpec parses a spec of the workspace.
func readSpec(t *testing.T, ws, rel string) *spec.Spec {
	t.Helper()
	s, err := spec.ParseFile(filepath.Join(ws, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// dispatchedAs returns a validated spec linked to a task id.
func dispatchedAs(id string) string {
	return strings.Replace(testSpecValidated, "dispatched_task_id: null", "dispatched_task_id: "+id, 1)
}

// TestDispatchRoute_RunStartsTheTask dispatches a spec and runs it at once: the
// task is in progress, both state changes are recorded, and the runner got it.
func TestDispatchRoute_RunStartsTheTask(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, "specs/local/a.md", testSpecValidated)
	resp := f.dispatch(t, true, "specs/local/a.md")

	tasks := f.tasks(t)
	if len(tasks) != 1 || len(resp.Dispatched) != 1 || resp.Dispatched[0].TaskID != tasks[0].ID.String() {
		t.Fatalf("tasks = %+v, response = %+v; want one dispatched task", tasks, resp)
	}
	if tasks[0].Status != store.TaskStatusInProgress {
		t.Errorf("status = %q, want in_progress", tasks[0].Status)
	}
	if calls := f.runner.RunCalls(); len(calls) != 1 || calls[0] != tasks[0].ID {
		t.Errorf("runner started %v, want the dispatched task", calls)
	}
	events, err := f.store.GetEvents(t.Context(), tasks[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	changes := 0
	for _, ev := range events {
		if ev.EventType == store.EventTypeStateChange {
			changes++
		}
	}
	if changes != 2 {
		t.Errorf("recorded %d state changes, want backlog and in_progress", changes)
	}
}

// What a spec is dispatched for takes the places of the workspace like any other task.
func TestDispatchRoute_RunStartsNoMoreThanThereIsRoomFor(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	const places = constants.DefaultMaxConcurrentTasks
	var paths []string
	for i := range places + 1 {
		paths = append(paths, fmt.Sprintf("specs/local/%d.md", i))
		writeTestSpec(t, f.ws, paths[i], testSpecValidated)
	}
	resp := f.dispatch(t, true, paths...)
	if len(resp.Dispatched) != len(paths) || len(resp.Errors) != 0 {
		t.Errorf("the answer is %+v, want a task for each spec", resp)
	}
	queued := 0
	for _, task := range f.tasks(t) {
		if task.QueuedAt != nil {
			queued++
		}
	}
	if queued != 1 {
		t.Errorf("%d tasks are queued, want the one without a place", queued)
	}
	if calls := f.runner.RunCalls(); len(calls) != places || f.store.CountByStatus(store.TaskStatusInProgress) != places {
		t.Errorf("%d agents work on %d tasks, and the workspace has %d places", len(calls), f.store.CountByStatus(store.TaskStatusInProgress), places)
	}
}

// TestDispatchRoute_DependencyOutsideTheBatch links the new task to the task of
// a dependency dispatched earlier. One whose header cannot be read is left out.
func TestDispatchRoute_DependencyOutsideTheBatch(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	earlier := seedTask(t, f.store, store.TaskStatusDone)
	writeTestSpec(t, f.ws, "specs/local/earlier.md", dispatchedAs(earlier))
	writeTestSpec(t, f.ws, "specs/local/broken.md", unparseableSpec)
	writeFanoutSpec(t, f.ws, "local/a.md", "validated", "A.",
		[]string{"specs/local/earlier.md", "specs/local/broken.md"}, nil)

	resp := f.dispatch(t, false, "specs/local/a.md")
	tasks := f.tasks(t)
	i := slices.IndexFunc(tasks, func(task store.Task) bool { return task.ID.String() == resp.Dispatched[0].TaskID })
	if i < 0 {
		t.Fatal("the dispatched task is not on the board")
	}
	if got := tasks[i].DependsOn; !slices.Equal(got, []string{earlier}) {
		t.Errorf("task depends on %v, want only %s", got, earlier)
	}
}

// TestDispatchRoute_TreeSaysWhatIsReady compares what the spec tree says about
// each spec with what dispatching it does.
func TestDispatchRoute_TreeSaysWhatIsReady(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	finished := strings.Replace(dispatchedAs(uuid.NewString()), "status: validated", "status: complete", 1)
	writeTestSpec(t, f.ws, "specs/local/finished.md", finished)
	writeTestSpec(t, f.ws, "specs/local/draft.md", specInStatus(spec.StatusDrafted))
	writeFanoutSpec(t, f.ws, "local/a.md", "validated", "A.", []string{"specs/local/finished.md"}, nil)
	writeFanoutSpec(t, f.ws, "local/b.md", "validated", "B.", []string{"specs/local/draft.md"}, nil)

	type node struct {
		Path string `json:"path"`
		spec.Readiness
	}
	tree := func() map[string]node {
		nodes := map[string]node{}
		rec := callRoute(t, f.h.GetSpecTree, http.MethodGet, "/api/specs/tree", "")
		for _, n := range decodeResponse[struct {
			Nodes []node `json:"nodes"`
		}](t, rec).Nodes {
			nodes[n.Path] = n
		}
		return nodes
	}
	for path, n := range tree() {
		wantBlocked := []string{}
		if path == "specs/local/b.md" {
			wantBlocked = []string{"specs/local/draft.md"}
		}
		if !slices.Equal(n.BlockedBy, wantBlocked) {
			t.Errorf("%s: blocked by %v, want %v", path, n.BlockedBy, wantBlocked)
		}
		if accepted := f.post(t, "dispatch", false, path).Code == http.StatusCreated; accepted != n.Dispatchable {
			t.Errorf("%s: the tree says dispatchable %v, dispatching it was accepted: %v", path, n.Dispatchable, accepted)
		}
	}
	for path, n := range tree() {
		if n.Dispatchable {
			t.Errorf("%s: dispatchable although it has a task or is not validated", path)
		}
	}
	for _, task := range f.tasks(t) {
		if len(task.DependsOn) != 0 {
			t.Errorf("task of %s waits for %v, want nothing: one dependency is complete, the other has no task", task.SpecSourcePath, task.DependsOn)
		}
	}
}

// failOnUnsavableBackend refuses to save tasks whose prompt says so.
type failOnUnsavableBackend struct{ store.StorageBackend }

func (b failOnUnsavableBackend) SaveTask(task *store.Task) error {
	if strings.Contains(task.Prompt, "unsavable") {
		return errors.New("injected save failure")
	}
	return b.StorageBackend.SaveTask(task)
}

// TestDispatchRoute_FailedBatchIsRolledBack dispatches two specs of which the
// second fails, once when its task is created and once when its file is
// written. No task stays on the board and no spec stays linked.
func TestDispatchRoute_FailedBatchIsRolledBack(t *testing.T) {
	t.Parallel()
	const first, second = "specs/local/a.md", "specs/other/b.md"
	t.Run("task cannot be created", func(t *testing.T) {
		fs, err := store.NewFilesystemBackend(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		s, err := storetest.NewStore(t, failOnUnsavableBackend{fs})
		if err != nil {
			t.Fatal(err)
		}
		f := newDispatchFixtureWithStore(t, s)
		writeTestSpec(t, f.ws, first, testSpecValidated)
		writeFanoutSpec(t, f.ws, "other/b.md", "validated", "unsavable", nil, nil)
		wantResponse(t, f.post(t, "dispatch", false, first, second), http.StatusInternalServerError, "task_not_saved")
		f.assertNothingDispatched(t, first, second)
	})
	t.Run("spec cannot be written", func(t *testing.T) {
		f := newDispatchFixture(t)
		writeTestSpec(t, f.ws, first, testSpecValidated)
		writeTestSpec(t, f.ws, second, testSpecValidated)
		makeReadOnlyDir(t, filepath.Join(f.ws, "specs", "other"))
		wantResponse(t, f.post(t, "dispatch", false, first, second),
			http.StatusInternalServerError, "spec_not_saved")
		f.assertNothingDispatched(t, first, second)
	})
}

// TestDispatchRoute_FolderRefusals dispatches a parent spec whose subtree
// cannot be dispatched as a whole. Nothing is dispatched.
func TestDispatchRoute_FolderRefusals(t *testing.T) {
	t.Parallel()
	const parent, child, other = "specs/local/p.md", "specs/local/p/c.md", "specs/local/other.md"
	cases := []struct {
		name, parent, child, want string
	}{
		{"the parent does not parse", unparseableSpec, testSpecValidated, "spec_unreadable"},
		{"every child is archived", testSpecValidated, specInStatus(spec.StatusArchived), "spec_without_leaves"},
		{"a child is complete", testSpecValidated, specInStatus(spec.StatusComplete), "spec_complete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newDispatchFixture(t)
			writeTestSpec(t, f.ws, parent, tc.parent)
			writeTestSpec(t, f.ws, child, tc.child)
			writeTestSpec(t, f.ws, other, testSpecValidated)
			wantResponse(t, f.post(t, "dispatch", false, parent, other), http.StatusBadRequest, tc.want)
			f.assertNothingDispatched(t, other)
		})
	}
}

// TestDispatchRoute_FailureLeavesEverySpecAsItWas dispatches a folder whose last
// file cannot be written, and one whose last task cannot be created. Specs that
// were drafted stay drafted.
func TestDispatchRoute_FailureLeavesEverySpecAsItWas(t *testing.T) {
	t.Parallel()
	const parent, middle, leaf, last = "specs/local/p.md", "specs/local/p/q.md", "specs/local/p/q/leaf.md", "specs/local/p/q/z.md"
	for _, tc := range []struct {
		name string
		fail func(t *testing.T, f *dispatchFixture)
	}{
		{"a spec cannot be written", func(t *testing.T, f *dispatchFixture) {
			makeReadOnlyDir(t, filepath.Join(f.ws, "specs", "local", "p"))
		}},
		{"a task cannot be created", func(t *testing.T, f *dispatchFixture) {
			writeFanoutSpec(t, f.ws, "local/p/q/z.md", "drafted", "unsavable", nil, nil)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs, err := store.NewFilesystemBackend(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			s, err := storetest.NewStore(t, failOnUnsavableBackend{fs})
			if err != nil {
				t.Fatal(err)
			}
			f := newDispatchFixtureWithStore(t, s)
			writeTestSpec(t, f.ws, parent, testSpecValidated)
			for _, path := range []string{middle, leaf, last} {
				writeTestSpec(t, f.ws, path, specInStatus(spec.StatusDrafted))
			}
			tc.fail(t, f)
			before := map[string]string{}
			for _, path := range []string{parent, middle, leaf, last} {
				before[path] = readTestFile(t, f.ws, path)
			}

			wantResponse(t, f.post(t, "dispatch", true, parent), http.StatusInternalServerError, "")
			for path, want := range before {
				if got := readTestFile(t, f.ws, path); got != want {
					t.Errorf("%s changed:\n%s\nwant:\n%s", path, got, want)
				}
			}
			f.assertNoTasks(t)
			if n := f.runner.RunCalls(); len(n) != 0 {
				t.Errorf("the runner started %v", n)
			}
		})
	}
}

// TestDispatchRoute_TaskIsCalledLikeItsSpec gives the task the title of the spec, and no tag
// that nobody has chosen.
func TestDispatchRoute_TaskIsCalledLikeItsSpec(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, "specs/local/a.md", testSpecValidated)
	f.dispatch(t, false, "specs/local/a.md")
	want := readSpec(t, f.ws, "specs/local/a.md").Title
	if task := f.tasks(t)[0]; want == "" || task.Title != want || len(task.Tags) != 0 {
		t.Errorf("the task is called %q and has the tags %q, want %q and none", task.Title, task.Tags, want)
	}
}

// TestDispatchRoute_UnparseableSpec reports a leaf that does not parse and
// still dispatches the other.
func TestDispatchRoute_UnparseableSpec(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, "specs/local/a.md", testSpecValidated)
	writeTestSpec(t, f.ws, "specs/local/bad.md", unparseableSpec)
	resp := f.dispatch(t, false, "specs/local/bad.md", "specs/local/a.md")
	if len(resp.Dispatched) != 1 || resp.Dispatched[0].SpecPath != "specs/local/a.md" {
		t.Errorf("dispatched = %+v, want the readable spec", resp.Dispatched)
	}
	if len(resp.Errors) != 1 || resp.Errors[0].Code != "spec_unreadable" {
		t.Errorf("errors = %+v, want the parse error of the other", resp.Errors)
	}
}

// TestDispatchRoute_UndispatchErrors undispatches specs that cannot be released
// next to two that can, of which one names no real task. The response lists each
// with its reason.
func TestDispatchRoute_UndispatchErrors(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	task := seedTask(t, f.store, store.TaskStatusDone)
	writeTestSpec(t, f.ws, "specs/local/good.md", dispatchedAs(task))
	writeTestSpec(t, f.ws, "specs/local/bad.md", unparseableSpec)
	writeTestSpec(t, f.ws, "specs/local/odd.md", dispatchedAs("task-1"))

	rec := f.post(t, "undispatch", false,
		"specs/local/none.md", "specs/local/bad.md", "specs/local/odd.md", "specs/local/good.md")
	wantResponse(t, rec, http.StatusOK, "")
	resp := decodeResponse[undispatchResponse](t, rec)
	if want := []specTask{{SpecPath: "specs/local/odd.md", TaskID: "task-1"}, {SpecPath: "specs/local/good.md", TaskID: task}}; !slices.Equal(resp.Undispatched, want) {
		t.Errorf("undispatched = %+v, want %+v", resp.Undispatched, want)
	}
	wantErrs := []string{"spec_not_found", "spec_unreadable"}
	if len(resp.Errors) != len(wantErrs) {
		t.Fatalf("errors = %+v, want %d", resp.Errors, len(wantErrs))
	}
	for i, want := range wantErrs {
		if resp.Errors[i].Code != want {
			t.Errorf("error %d = %+v, want %q", i, resp.Errors[i], want)
		}
	}
	if s := readSpec(t, f.ws, "specs/local/good.md"); s.DispatchedTaskID != nil {
		t.Errorf("the released spec still names task %s", *s.DispatchedTaskID)
	}
}

// TestDispatchRoute_UndispatchReadOnlySpec reports a spec file that cannot be
// rewritten and keeps its link.
func TestDispatchRoute_UndispatchReadOnlySpec(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	task := seedTask(t, f.store, store.TaskStatusDone)
	writeTestSpec(t, f.ws, "specs/local/a.md", dispatchedAs(task))
	makeReadOnlyDir(t, filepath.Join(f.ws, "specs", "local"))
	wantResponse(t, f.post(t, "undispatch", false, "specs/local/a.md"), http.StatusBadRequest, "spec_not_saved")
	if s := readSpec(t, f.ws, "specs/local/a.md"); s.DispatchedTaskID == nil || *s.DispatchedTaskID != task {
		t.Errorf("task link = %v, want %s", s.DispatchedTaskID, task)
	}
}

// TestDispatchRoute_RefusedRequests lists requests refused before any spec is
// read.
func TestDispatchRoute_RefusedRequests(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	writeTestSpec(t, f.ws, "specs/local/a.md", testSpecValidated)
	noFolder := &dispatchFixture{h: newStaticWorkspaceHandler(t, nil)}

	for _, action := range []string{"dispatch", "undispatch"} {
		wantResponse(t, f.post(t, action, false), http.StatusBadRequest, "spec_path_missing")
		wantResponse(t, doSpecTransition(t, f.h, map[string]any{"action": action, "specs": "all"}), http.StatusBadRequest, "invalid_body")
		wantResponse(t, noFolder.post(t, action, false, "specs/local/a.md"), http.StatusServiceUnavailable, "no_workspace")
	}

	const target = "/api/specs/transition"
	wantResponse(t, callRoute(t, f.h.SpecTransition, http.MethodPost, target, "{"), http.StatusBadRequest, "invalid_body")
	wantResponse(t, callWithBrokenBody(f.h.SpecTransition, http.MethodPost, target, errors.New("connection reset")),
		http.StatusBadRequest, "invalid_body")
	wantResponse(t, callWithBrokenBody(f.h.SpecTransition, http.MethodPost, target, &http.MaxBytesError{Limit: 1}),
		http.StatusRequestEntityTooLarge, "body_too_large")
}
