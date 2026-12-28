// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// updated is when the tasks of these tests have changed last.
var updated = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// taskFrom converts a task that has these fields beside its ID and its times, and returns it
// as the server reads it. more are other files of the task.
func taskFrom(t *testing.T, has string, more map[string]string) (home, *store.Store, *store.Task) {
	t.Helper()
	files := map[string]string{"workspaces.json": aList, taskPath + "task.json": fmt.Sprintf(
		`{"id":%q,"prompt":"Do it","created_at":%q,"updated_at":%q%s}`, aTask, updated.Format(time.RFC3339), updated.Format(time.RFC3339), has,
	)}
	for name, content := range more {
		files[taskPath+name] = content
	}
	h := homeWith(t, files).migrated()
	s, task := h.task()
	return h, s, task
}

func (h home) task() (*store.Store, *store.Task) {
	h.Helper()
	s, err := storetest.NewFileStore(h, filepath.Join(h.Data, aWorkspace))
	h.must(err)
	task, err := s.GetTask(h.Context(), uuid.MustParse(aTask))
	h.must(err)
	return s, task
}

func TestFieldsOfTasks(t *testing.T) {
	other, another := uuid.NewString(), uuid.NewString()
	if another < other {
		other, another = another, other
	}
	folder := t.TempDir()
	for name, c := range map[string]struct {
		has  string
		want any
		is   func(*store.Task) any
	}{
		"no status": {``, store.TaskStatusBacklog, func(t *store.Task) any { return t.Status }},
		"no budget for retries": {``, map[store.FailureCategory]int{"container_crash": 2, "sync_error": 2, "worktree_setup": 1},
			func(t *store.Task) any { return t.AutoRetryBudget }},
		"a budget for retries": {`,"auto_retry_budget":{"sync_error":1}`, map[store.FailureCategory]int{"sync_error": 1},
			func(t *store.Task) any { return t.AutoRetryBudget }},

		"a model":                 {`,"model":"opus"`, "opus", func(t *store.Task) any { return t.EffectiveModel() }},
		"a model and the choice":  {`,"model":"opus","model_override":"haiku"`, "haiku", func(t *store.Task) any { return t.EffectiveModel() }},
		"a program in capitals":   {`,"sandbox":" Codex "`, "codex", func(t *store.Task) any { return string(t.Sandbox) }},
		"programs for activities": {`,"sandbox_by_activity":{" Testing ":"CODEX","title":"none"}`, "map[testing:codex]", func(t *store.Task) any { return fmt.Sprint(t.SandboxByActivity) }},

		"dependencies": {
			`,"depends_on":["` + another + `"," ` + strings.ToUpper(other) + `","` + another + `","no id"]`,
			[]string{other, another}, func(t *store.Task) any { return t.DependsOn },
		},
		"dependencies that are none": {`,"depends_on":["no id"]`, 0, func(t *store.Task) any { return len(t.DependsOn) }},

		"limits":          {`,"timeout":30,"max_cost_usd":1.5,"max_input_tokens":9`, store.Budget{Minutes: 30, CostUSD: 1.5, Tokens: 9}, func(t *store.Task) any { return t.Budget }},
		"the hour of all": {`,"timeout":60`, store.Budget{}, func(t *store.Task) any { return t.Budget }},
		"a budget":        {`,"schema_version":6,"budget":{"minutes":5}`, store.Budget{Minutes: 5}, func(t *store.Task) any { return t.Budget }},
		"no count":        {`,"retry_history":[{},{}]`, 3, func(t *store.Task) any { return t.ExecutionAttempt }},
		"a count":         {`,"retry_history":[{}],"execution_attempt":7`, 7, func(t *store.Task) any { return t.ExecutionAttempt }},
		"agents in a graph": {
			`,"lineage":"old","trace":"{\"Nodes\":[{\"ID\":\"x/plan\",\"Name\":\"plan\",\"Role\":\"Planner\",\"Status\":\"done\"},{\"Name\":\"build\",\"Status\":\"failed\"}],\"Edges\":[]}"`,
			[]store.StepRun{{Agent: "plan", Name: "Planner", Turn: 1, Outcome: store.StepDone}, {Agent: "build", Turn: 1, Outcome: store.StepFailed}},
			func(t *store.Task) any { return t.Steps },
		},
		"its first name":      {`,"lineage":"{\"Nodes\":[{\"Name\":\"plan\"}]}"`, "plan", func(t *store.Task) any { return t.Steps[0].Agent }},
		"a graph without end": {`,"trace":"{"`, 0, func(t *store.Task) any { return len(t.Steps) }},
		"a clean review":      {`,"review_unresolved":0`, store.ReviewClean, func(t *store.Task) any { return t.ReviewOutcome }},
		"a review":            {`,"review_unresolved":2`, store.ReviewAttacks, func(t *store.Task) any { return t.ReviewOutcome }},
		"no review":           {``, store.ReviewOutcome(""), func(t *store.Task) any { return t.ReviewOutcome }},
		"one without end":     {`,"review_outcome":"unfinished"`, store.ReviewUnfinished, func(t *store.Task) any { return t.ReviewOutcome }},
		"accepted work":       {`,"status":"committing"`, store.Landing{AcceptedAt: updated}, func(t *store.Task) any { return *t.Landing }},
		"a routine":           {`,"kind":"routine","routine_spawn_kind":"idea"`, true, func(t *store.Task) any { return t.IsRoutine() }},
		"a kind that is gone": {`,"kind":"idea-agent"`, store.TaskKindTask, func(t *store.Task) any { return t.Kind }},

		"work that did not land": {
			`,"status":"failed","failure_category":"commit_error","worktree_paths":{"/code":"/w"}`,
			"waiting  other", func(t *store.Task) any {
				return fmt.Sprint(t.Status, " ", t.FailureCategory, " ", t.Landing.Stop.Problem)
			},
		},
		"the same in the archive": {
			`,"status":"failed","archived":true,"failure_category":"commit_error","worktree_paths":{"/code":"/w"}`,
			store.TaskStatusFailed, func(t *store.Task) any { return t.Status },
		},
		"another failure": {`,"status":"failed","failure_category":"agent_error"`, store.TaskStatusFailed, func(t *store.Task) any { return t.Status }},

		"finished work": {
			`,"status":"done","commit_hashes":{"` + jsonPath(folder) + `":"c1"},"base_commit_hashes":{"` + jsonPath(folder) + `":"c0"}`,
			[]store.Merge{{At: updated, Commits: map[string]string{folder: "c1"}, Bases: map[string]string{folder: "c0"}}},
			func(t *store.Task) any { return t.Merges },
		},
		"work that lands": {`,"status":"committing","commit_hashes":{"/code":"c1"}`, 0, func(t *store.Task) any { return len(t.Merges) }},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, task := taskFrom(t, c.has, nil)
			if is := reflect.Indirect(reflect.ValueOf(c.is(task))).Interface(); !reflect.DeepEqual(is, c.want) {
				t.Errorf("task has %#v, want %#v", is, c.want)
			}
		})
	}
}

func jsonPath(path string) string { return strings.ReplaceAll(path, `\`, `\\`) }

func TestATaskWithoutTimesHasThoseOfItsFile(t *testing.T) {
	h := homeWith(t, map[string]string{taskPath + "task.json": `{"id":"` + aTask + `","prompt":"Do it"}`})
	h.must(os.Chtimes(h.path(taskPath+"task.json"), updated, updated))
	_, task := h.migrated().task()
	if !task.CreatedAt.Equal(updated) || !task.UpdatedAt.Equal(updated) {
		t.Errorf("made %v and changed %v, want both %v", task.CreatedAt, task.UpdatedAt, updated)
	}
}

func TestWhatAFailedTestSaidIsAMessage(t *testing.T) {
	_, _, task := taskFrom(t, `,"inbox":[{"id":"22222222-2222-4222-8222-222222222222","from":{"kind":"person"},"text":"Hello"}],"pending_test_feedback":"It fails"`, nil)
	if len(task.Inbox) != 2 || task.Inbox[0].Text != "Hello" {
		t.Fatalf("inbox = %+v", task.Inbox)
	}
	is := task.Inbox[1]
	if is.Text != "It fails" || is.From.Kind != store.FromWallfacer || is.About != store.AboutTest || !is.Sent.Equal(updated) || is.ID == uuid.Nil {
		t.Errorf("message = %+v", is)
	}
}

func TestWhatNothingReadsIsDropped(t *testing.T) {
	h, _, _ := taskFrom(t, `,"schema_version":3,"refine_sessions":[{"id":"r"}],"current_refinement":{"id":"r"},"kind":"task",
		"environment":{"container_image":"i","container_digest":"d","model_name":"opus"},"unknown":[1]`, nil)
	is := fields(t, h.read(taskPath+"task.json"))
	for _, name := range []string{"schema_version", "refine_sessions", "current_refinement", "kind"} {
		if _, has := is[name]; has {
			t.Errorf("the task still has %s", name)
		}
	}
	if env := is["environment"]; !reflect.DeepEqual(env, map[string]any{"model_name": "opus"}) {
		t.Errorf("environment = %v", env)
	}
	if is["unknown"] == nil {
		t.Error("a field that nobody knows is gone")
	}
}

func TestATryOfAProgramIsNoTask(t *testing.T) {
	h := homeWith(t, map[string]string{taskPath + "task.json": `{"id":"` + aTask + `","tags":["sandbox-test"]}`}).migrated()
	if h.has(taskPath) || !h.has(h.before()+"/"+taskPath+"task.json") {
		t.Errorf("files = %v", slices.Sorted(maps.Keys(h.all(true))))
	}
}

func TestATaskThatCannotBeReadStays(t *testing.T) {
	h := homeWith(t, map[string]string{
		taskPath + "task.json": `{"id":`,
		"data/" + aWorkspace + "/22222222-2222-4222-8222-222222222222/traces/0001.json": "{}",
		"data/" + aWorkspace + "/notes/n.md":                                            "A note",
	}).migrated()
	if h.read(taskPath+"task.json") != `{"id":` || h.has("format.json") != h.has("data/format.json") {
		t.Errorf("files = %v", h.all(true))
	}
}

func TestMessagesOfPeople(t *testing.T) {
	event := func(id int, kind, data string) string {
		return fmt.Sprintf(`{"id":%d,"task_id":%q,"event_type":%q,"data":%s,"created_at":%q,"actor_sub":"p1"}`, id, aTask, kind, data, updated.Format(time.RFC3339))
	}
	_, s, _ := taskFrom(t, `,"status":"done"`, map[string]string{
		"traces/compact.ndjson": event(1, "system", `{"kind":"feedback"}`) + "\n" + event(2, "feedback", `{"message":"Shorter"}`) + "\n{\"feedback\"\n",
		"traces/0003.json":      event(3, "feedback", `{"message":"Longer"}`),
		"traces/0004.json":      event(4, "output", `{"result":"Done"}`),
	})
	events, err := s.GetEvents(t.Context(), uuid.MustParse(aTask))
	if err != nil || len(events) != 4 {
		t.Fatalf("events = %v, %v", events, err)
	}
	for i, text := range map[int]string{1: "Shorter", 2: "Longer"} {
		data := fields(t, string(events[i].Data))
		if events[i].EventType != store.EventTypeMessage || data["text"] != text || !reflect.DeepEqual(data["from"], map[string]any{"kind": "person", "person": "p1"}) {
			t.Errorf("event %d = %s %v", i, events[i].EventType, data)
		}
	}
	if events[0].EventType != store.EventTypeSystem || events[3].EventType != store.EventTypeOutput {
		t.Errorf("events = %v, want the others to stay", events)
	}
}

// A turn has a list of what its agent did, which the program that ran in it is needed for.
func TestTurnsListWhatTheirAgentDid(t *testing.T) {
	const (
		byClaude = `{"type":"result","result":"By Claude"}`
		byCodex  = `{"type":"item.completed","item":{"type":"agent_message","text":"By Codex"}}`
		cut      = `{"type":"system","subtype":"truncation_notice","total_bytes":9}`
	)
	_, s, _ := taskFrom(t, `,"environment":{"sandbox":"codex"}`, map[string]string{
		"outputs/turn-0001.json":         byCodex + "\n" + cut + "\n",
		"outputs/turn-0002.json":         byClaude,
		"outputs/turn-0003.json":         byClaude,
		"outputs/turn-0003.events.jsonl": "kept\n",
		"outputs/turn-0004.stderr.txt":   "no",
		"turn-usage.jsonl":               `{"turn":2,"sandbox":"claude"}` + "\n" + `{"turn":1,"sandbox":"claude","sub_agent":"review"}` + "\n\n",
	})
	for turn, want := range map[int]string{1: "By Codex", 2: "By Claude", 3: "kept"} {
		is, err := s.TurnEvents(t.Context(), uuid.MustParse(aTask), turn)
		if err != nil || !strings.Contains(string(is), want) {
			t.Errorf("turn %d: %s, %v, want %s", turn, is, err, want)
		}
		if turn == 1 && !strings.Contains(string(is), cut) {
			t.Errorf("turn 1 does not say that its output was cut: %s", is)
		}
	}
	used, err := s.GetTurnUsages(uuid.MustParse(aTask))
	if err != nil || len(used) != 2 || used[0].SubAgent != store.SandboxActivityImplementation || used[1].SubAgent != store.SandboxActivityReview {
		t.Errorf("used = %+v, %v", used, err)
	}
}

// The branch that was checked out counted for work that did not say where it goes.
func TestWorkSaysWhereItGoes(t *testing.T) {
	repo, landed, plain := testrepo.New(t, "a.txt", "a"), testrepo.New(t, "a.txt", "a"), t.TempDir()
	if err := exec.Command("git", "-C", repo, "checkout", "-q", "-b", "work").Run(); err != nil {
		t.Fatal(err)
	}
	_, _, task := taskFrom(t, fmt.Sprintf(`,"worktree_paths":{%q:"/w1",%q:"/w2","/gone":"/w3"},"commit_hashes":{%q:"c1"},"targets":{%q:"release"}`,
		repo, plain, landed, landed), nil)
	if want := map[string]string{repo: "work", landed: "release"}; !maps.Equal(task.Targets, want) {
		t.Errorf("targets = %v, want %v", task.Targets, want)
	}
}

// A copy of a folder says what it was made from, so that a change of the person is noticed.
func TestACopySaysWhatItWasMadeFrom(t *testing.T) {
	folder := t.TempDir()
	write := func(dir, name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(folder, "mine.txt", "1")
	write(folder, "both.txt", "1")
	copied := filepath.Join(t.TempDir(), "copy")
	if err := foldercopy.Make(folder, copied); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(copied, ".git", "wallfacer-folder.json")); err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(t.TempDir(), "damaged")
	if err := os.MkdirAll(filepath.Join(damaged, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	taskFrom(t, fmt.Sprintf(`,"worktree_paths":{%q:%q,"/other":%q}`, folder, copied, damaged), nil)

	write(copied, "mine.txt", "2")
	write(copied, "both.txt", "2")
	write(folder, "both.txt", "3")
	changes, err := foldercopy.Compare(copied, folder)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"both.txt"}; !slices.Equal(changes.Clash, want) {
		t.Errorf("changed by both = %v, want %v", changes.Clash, want)
	}
	if list, err := exec.Command("git", "-C", copied, "worktree", "list", "--porcelain").Output(); err != nil || strings.Count(string(list), "worktree ") != 1 {
		t.Errorf("worktrees of the copy = %s, %v, want only itself", list, err)
	}
}

// A backup of an earlier version has its form, which nobody looks at when it is restored.
func TestARestoredBackupIsConverted(t *testing.T) {
	was := homeWith(t, earlier())
	file := filepath.Join(t.TempDir(), "backup.zip")
	if _, err := backup.Write(t.Context(), was.Place, file, backup.Options{Version: "v0.8.0"}); err != nil {
		t.Fatal(err)
	}
	h := homeWith(t, nil).migrated()
	if _, err := backup.Restore(t.Context(), h.Place, file); err != nil {
		t.Fatal(err)
	}
	if _, task := h.migrated().task(); task.EffectiveModel() != "opus" {
		t.Errorf("task = %+v", task)
	}
	if !h.has("workspaces.json") || !h.has("agent-sessions/k/threads.json") {
		t.Errorf("files = %v", slices.Sorted(maps.Keys(h.all(false))))
	}
}

// What was kept when a folder was converted is of no use on another computer.
func TestABackupHasNoFilesFromBefore(t *testing.T) {
	h := homeWith(t, earlier()).migrated()
	file := filepath.Join(t.TempDir(), "backup.zip")
	if _, err := backup.Write(t.Context(), h.Place, file, backup.Options{}); err != nil {
		t.Fatal(err)
	}
	other := homeWith(t, nil)
	if _, err := backup.Restore(t.Context(), other.Place, file); err != nil {
		t.Fatal(err)
	}
	for name := range other.all(true) {
		if strings.Contains(name, backup.MigrationPrefix) {
			t.Errorf("the backup has %s", name)
		}
	}
	other.migrated()
	if found, _ := filepath.Glob(other.path(backup.MigrationPrefix + "*")); len(found) > 0 {
		t.Error("a backup of the present form was converted")
	}
}
