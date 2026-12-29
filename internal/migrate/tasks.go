// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/running"
)

const taskFile = "task.json"

// tasksForm is the form since which a task is stored as it is now.
const tasksForm = 1

func (m *migration) hasEarlierTasks() (bool, error) {
	if isNew, err := isEmpty(m.Data); err != nil || isNew {
		return false, err
	}
	is, err := numberOf(m.Data)
	return is.Format < format || m.haveMoved(is.Copies), err
}

// beginTasks says of a folder for tasks that has none yet that it has the present form.
// Nothing in it has to change, so another Neutron that uses the rest is no obstacle: one
// can be started beside it with tasks of its own.
func (m *migration) beginTasks() error {
	if _, err := os.Stat(m.Config); errors.Is(err, fs.ErrNotExist) {
		return nil // nobody has used Neutron here
	}
	if isNew, err := isEmpty(m.Data); err != nil || !isNew {
		return err
	}
	if err := os.MkdirAll(m.Data, 0o755); err != nil {
		return err
	}
	return setNumber(m.Data, m.copies())
}

// isEmpty reports whether nothing is in a folder, or it is not there. A server says that it
// has the folder before anything is converted, and that is no content.
func isEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() != running.Name }), err
}

// convertData converts the tasks of all workspaces, also of those that nobody opens and those
// that are deleted but can still be restored.
func (m *migration) convertData() error {
	if err := os.MkdirAll(m.Data, 0o755); err != nil {
		return err
	}
	was, err := numberOf(m.Data)
	if err != nil {
		return err
	}
	tasks, err := m.tasks()
	if err != nil {
		return err
	}
	// First, because the other steps look into the working copies.
	copies, err := m.moveCopies(tasks, was.Copies)
	if err != nil {
		return err
	}
	if was.Format < tasksForm {
		if len(tasks) > 0 {
			logger.Main.Info("reading the tasks of an earlier version", "tasks", len(tasks))
		}
		c := &conversion{aside: m.data, branches: map[string]string{}}
		if err := each(tasks, c.convertTask); err != nil {
			return err
		}
	}
	return setNumber(m.Data, copies)
}

// each converts tasks, several at a time.
func each(tasks []string, convert func(dir string) error) error {
	var all errgroup.Group
	all.SetLimit(runtime.GOMAXPROCS(0))
	for _, dir := range tasks {
		all.Go(func() error {
			if err := convert(dir); err != nil {
				return fmt.Errorf("task %s: %w", filepath.Base(dir), err)
			}
			return nil
		})
	}
	return all.Wait()
}

// tasks returns the folders of all tasks.
func (m *migration) tasks() ([]string, error) {
	workspaces, err := foldersIn(m.Data)
	if err != nil {
		return nil, err
	}
	var tasks []string
	for _, workspace := range workspaces {
		each, err := foldersIn(workspace)
		if err != nil {
			return nil, err
		}
		for _, dir := range each {
			if _, err := uuid.Parse(filepath.Base(dir)); err == nil {
				tasks = append(tasks, dir)
			}
		}
	}
	return tasks, nil
}

// conversion converts tasks, several at a time.
type conversion struct {
	aside *aside

	mu       sync.Mutex
	branches map[string]string // that repositories have checked out
}

func (c *conversion) convertTask(dir string) error {
	file := filepath.Join(dir, taskFile)
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // it was not finished, or is half deleted
	}
	if err != nil {
		return err
	}
	raw, err := wholefile.Read(file)
	if err != nil {
		return err
	}
	var was earlierTask
	if err := json.Unmarshal(raw, &was, jsonopt.Read); err != nil {
		logger.Main.Warn("a task that cannot be read stays as it is", "file", file, "error", err)
		return nil
	}
	if slices.Contains(was.Tags, "sandbox-test") { // a try of a program, which was no work
		return c.aside.move(dir)
	}
	if err := errors.Join(
		c.aside.replaceRecord(file, func(raw []byte) (*record, error) { return c.convertRecord(raw, info.ModTime()) }),
		c.aside.replaceLines(filepath.Join(dir, "turn-usage.jsonl"), nameActivity("implementation")),
		c.convertHistory(filepath.Join(dir, "traces")),
		listEvents(dir, was.program()),
	); err != nil {
		return err
	}
	for _, worktree := range was.Worktrees {
		recordCopy(worktree)
	}
	return nil
}

// earlierTask has the fields of a task that are looked at.
type earlierTask struct {
	Status    string    `json:"status"`
	Archived  bool      `json:"archived"`
	Kind      string    `json:"kind"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	DependsOn []string  `json:"depends_on"`

	Model             string            `json:"model"`
	ModelOverride     *string           `json:"model_override"`
	Sandbox           string            `json:"sandbox"`
	SandboxByActivity map[string]string `json:"sandbox_by_activity"`
	Environment       *struct {
		Sandbox string `json:"sandbox"`
	} `json:"environment"`

	// The limits of before schema version 6.
	Timeout        int     `json:"timeout"` // in minutes
	MaxCostUSD     float64 `json:"max_cost_usd"`
	MaxInputTokens int     `json:"max_input_tokens"`

	ExecutionAttempt int            `json:"execution_attempt"`
	RetryHistory     []struct{}     `json:"retry_history"`
	AutoRetryBudget  map[string]int `json:"auto_retry_budget"`
	FailureCategory  string         `json:"failure_category"`

	Trace            *string    `json:"trace"`
	Lineage          *string    `json:"lineage"` // the first name of trace
	ReviewOutcome    string     `json:"review_outcome"`
	ReviewUnresolved *int       `json:"review_unresolved"`
	Inbox            []any      `json:"inbox"`
	PendingTest      string     `json:"pending_test_feedback"` // what a failed test said
	Landing          *struct{}  `json:"landing"`
	Merges           []struct{} `json:"merges"`
	Pulls            any        `json:"pulls"`
	CommitHashes     folders    `json:"commit_hashes"`
	BaseCommitHashes folders    `json:"base_commit_hashes"`
	Worktrees        folders    `json:"worktree_paths"`
	Targets          folders    `json:"targets"`
}

// folders has something for each folder of a task, by its path.
type folders map[string]string

// program returns the one that a task ran, as far as it is known.
func (t *earlierTask) program() harness.ID {
	if id, ok := harness.ParseID(t.Sandbox); ok {
		return id
	}
	if t.Environment != nil {
		return harness.NormalizeID(t.Environment.Sandbox)
	}
	return ""
}

// A task is one that is being converted.
type task struct {
	*record
	was earlierTask
}

// convertRecord converts what is in the file of a task.
func (c *conversion) convertRecord(raw []byte, modified time.Time) (*record, error) {
	t := task{}
	var err error
	if t.record, err = parse(raw, &t.was); err != nil {
		return nil, err
	}
	t.fillIn(modified)
	t.nameModel()
	t.nameDependencies()
	t.makeBudget()
	t.countAttempts()
	t.nameOutcomes()
	t.listSteps()
	t.makeLanding()
	t.listMerge()
	c.nameTargets(t)
	t.dropUnused()
	return t.record, nil
}

// fillIn sets what the first versions left out.
func (t *task) fillIn(modified time.Time) {
	if t.was.Status == "" {
		t.was.Status = "backlog"
		t.set("status", t.was.Status)
	}
	if t.was.CreatedAt.IsZero() {
		t.set("created_at", modified)
	}
	if t.was.UpdatedAt.IsZero() {
		t.was.UpdatedAt = modified
		t.set("updated_at", modified)
	}
	if t.was.AutoRetryBudget == nil {
		t.set("auto_retry_budget", map[string]int{"container_crash": 2, "sync_error": 2, "worktree_setup": 1})
	}
}

func (t *task) nameModel() {
	if t.was.Model != "" && t.was.ModelOverride == nil {
		t.set("model_override", t.was.Model)
	}
	t.drop("model")
	if name := harness.NormalizeID(t.was.Sandbox); string(name) != t.was.Sandbox {
		t.set("sandbox", name)
	}
	programs := map[string]harness.ID{}
	for activity, program := range t.was.SandboxByActivity {
		if id, ok := harness.ParseID(program); ok {
			programs[strings.ToLower(strings.TrimSpace(activity))] = id
		}
	}
	same := func(id harness.ID, name string) bool { return string(id) == name }
	if !maps.EqualFunc(programs, t.was.SandboxByActivity, same) {
		t.set("sandbox_by_activity", programs)
	}
}

// nameDependencies names the tasks that have to be done first each once and in one form.
func (t *task) nameDependencies() {
	var ids []string
	for _, name := range t.was.DependsOn {
		if id, err := uuid.Parse(strings.TrimSpace(name)); err == nil {
			ids = append(ids, id.String())
		}
	}
	slices.Sort(ids)
	if ids = slices.Compact(ids); !slices.Equal(ids, t.was.DependsOn) {
		t.set("depends_on", ids)
	}
}

// makeBudget makes a budget of the limits at which a task was stopped. Every task had one
// hour when nobody had chosen another time, which says nothing about the task.
func (t *task) makeBudget() {
	if t.was.Timeout == 60 {
		t.was.Timeout = 0
	}
	budget := map[string]any{}
	if t.was.Timeout != 0 {
		budget["minutes"] = t.was.Timeout
	}
	if t.was.MaxCostUSD != 0 {
		budget["cost_usd"] = t.was.MaxCostUSD
	}
	if t.was.MaxInputTokens != 0 {
		budget["tokens"] = t.was.MaxInputTokens
	}
	if _, has := t.fields["budget"]; !has && len(budget) > 0 {
		t.set("budget", budget)
	}
	t.drop("timeout", "max_cost_usd", "max_input_tokens")
}

func (t *task) countAttempts() {
	if t.was.ExecutionAttempt == 0 {
		t.set("execution_attempt", len(t.was.RetryHistory)+1)
	}
}

// listSteps names the agents that took part in a run of the engine that is gone. When each of
// them worked was not stored.
func (t *task) listSteps() {
	was := cmp.Or(t.was.Trace, t.was.Lineage)
	t.drop("trace", "lineage")
	if was == nil {
		return
	}
	var graph struct {
		Nodes []struct{ Name, Role, Status string }
	}
	if err := json.Unmarshal([]byte(*was), &graph, jsonopt.Read); err != nil {
		return // the drawing of a run is no reason to give up the task
	}
	var steps []map[string]any
	for _, n := range graph.Nodes {
		outcome := "done"
		if n.Status == "failed" {
			outcome = "failed"
		}
		steps = append(steps, map[string]any{"agent": n.Name, "name": n.Role, "turn": 1, "outcome": outcome})
	}
	if len(steps) > 0 {
		t.set("steps", steps)
	}
}

// nameOutcomes says of a review and of a test what they came to, as it is said today.
func (t *task) nameOutcomes() {
	if t.was.ReviewOutcome == "" && t.was.ReviewUnresolved != nil {
		outcome := "attacks"
		if *t.was.ReviewUnresolved == 0 {
			outcome = "clean"
		}
		t.set("review_outcome", outcome)
	}
	if t.was.PendingTest != "" {
		t.set("inbox", append(t.was.Inbox, map[string]any{
			"id": uuid.NewString(), "from": map[string]string{"kind": "wallfacer"}, "about": "test",
			"text": t.was.PendingTest, "sent": t.was.UpdatedAt,
		}))
	}
	t.drop("lineage", "pending_test_feedback")
}

// makeLanding gives accepted work its place in the line. Work that could not land was a
// failed task; now the task waits for its person.
func (t *task) makeLanding() {
	landing := map[string]any{"accepted_at": t.was.UpdatedAt}
	switch {
	case t.was.Status == "committing" && t.was.Landing == nil:
	case t.was.Status == "failed" && t.was.FailureCategory == "commit_error" && !t.was.Archived && len(t.was.Worktrees) > 0:
		t.set("status", "waiting")
		t.drop("failure_category")
		landing["stop"] = map[string]string{
			"problem": "other",
			"text":    "The work could not be merged. See the history of the task, then accept it again.",
		}
	default:
		return
	}
	t.set("landing", landing)
}

// listMerge lists the one time that the work of a finished task has landed.
func (t *task) listMerge() {
	if t.was.Status != "done" || len(t.was.Merges) > 0 || len(t.was.CommitHashes) == 0 {
		return
	}
	merge := map[string]any{"at": t.was.UpdatedAt, "commits": t.was.CommitHashes}
	if len(t.was.BaseCommitHashes) > 0 {
		merge["bases"] = t.was.BaseCommitHashes
	}
	if t.was.Pulls != nil {
		merge["pulls"] = t.was.Pulls
	}
	t.set("merges", []any{merge})
}

// dropUnused drops what nothing reads: how prompts were refined, in which container an agent
// ran, and what the tasks of a routine were.
func (t *task) dropUnused() {
	t.drop("schema_version", "refine_sessions", "current_refinement", "routine_spawn_kind")
	if t.was.Kind != "routine" {
		t.drop("kind")
	}
	if t.was.Environment == nil {
		return
	}
	env, err := parse(t.fields["environment"], &struct{}{})
	if err != nil {
		return // it was read a moment ago
	}
	if env.drop("container_image", "container_digest"); env.changed {
		t.set("environment", env.fields)
	}
}

// nameTargets stores the branches that the work of a task goes back onto. It was the one that
// was checked out when somebody asked.
func (c *conversion) nameTargets(t task) {
	targets := maps.Clone(t.was.Targets)
	if targets == nil {
		targets = folders{}
	}
	for _, work := range []folders{t.was.Worktrees, t.was.CommitHashes} {
		for folder := range work {
			if targets[folder] != "" || foldercopy.Is(t.was.Worktrees[folder]) {
				continue
			}
			if branch := c.branchOf(folder); branch != "" {
				targets[folder] = branch
			}
		}
	}
	if len(targets) > len(t.was.Targets) {
		t.set("targets", targets)
	}
}

// branchOf returns the branch that a repository has checked out, and nothing for a folder
// that is none.
func (c *conversion) branchOf(folder string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	branch, known := c.branches[folder]
	if !known {
		if gitutil.HasCommits(folder) {
			branch, _ = gitutil.DefaultBranch(folder) // without one the target stays unknown
		}
		c.branches[folder] = branch
	}
	return branch
}
