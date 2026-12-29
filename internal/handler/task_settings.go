// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskPromptMissing = newFailure(http.StatusBadRequest, "task_prompt_missing",
		"The task has no prompt. Write what the agent should do.")
	failTaskSettingRange = newFailure(http.StatusUnprocessableEntity, "task_setting_out_of_range",
		"A part of the budget is no amount. Enter a number that is not below zero.")
	failTaskHarnessUnknown = newFailure(http.StatusUnprocessableEntity, "task_harness_unknown",
		"The task names an agent or an activity that does not exist. Choose one of those listed.")
	failTaskModelUnusable = newFailure(http.StatusBadRequest, "task_model_unusable",
		"The model chosen for the task is not ready. Connect its account in Settings › Models, then try again.")
	failTaskFlowUnknown = newFailure(http.StatusUnprocessableEntity, "task_flow_unknown",
		"The task names a workflow that does not exist. Choose one of those listed.")
	failTaskNotSaved = newFailure(http.StatusInternalServerError, "task_not_saved",
		"The task could not be saved. Check that there is room on the disk, then try again.")
	failTaskNotInBacklog = newFailure(http.StatusConflict, "task_not_in_backlog",
		"The task has left the backlog, so it can no longer be changed or moved.")
	failTaskSchedule = newFailure(http.StatusBadRequest, "task_schedule_invalid",
		"The time at which the task should start cannot be read. Choose a date and a time.")
	failTaskPattern = newFailure(http.StatusBadRequest, "task_pattern_invalid",
		"A pattern for the test result cannot be read. Correct it and try again.")
	failTaskDependencyInvalid = newFailure(http.StatusBadRequest, "task_dependency_invalid",
		"What the task should wait for is not a task. Choose tasks from the board.")
	failTaskDependencyUnknown = newFailure(http.StatusUnprocessableEntity, "task_dependency_unknown",
		"A task that this one should wait for does not exist or was deleted. Choose another one.")
	failTaskDependencyCycle = newFailure(http.StatusUnprocessableEntity, "task_dependency_cycle",
		"These tasks would wait for each other and never start. Remove one of the dependencies.")
)

// taskSettings are what a person can set for a task apart from its text: when it
// is created, alone or in a batch, while it waits in the backlog, and in a
// routine for the tasks it makes. One that a request leaves out is nil.
type taskSettings struct {
	Budget             *store.Budget                         `json:"budget,omitzero"` // takes the place of the one before
	Model              *string                               `json:"model,omitzero"`
	Sandbox            *harness.ID                           `json:"sandbox,omitzero"`
	SandboxByActivity  *map[store.SandboxActivity]harness.ID `json:"sandbox_by_activity,omitzero"`
	CustomPassPatterns []string                              `json:"custom_pass_patterns,omitzero"`
	CustomFailPatterns []string                              `json:"custom_fail_patterns,omitzero"`
}

// taskText is what a new task is about: the part of a request to create one
// that taskSettings does not have.
type taskText struct {
	Prompt         string         `json:"prompt"`
	Files          []uuid.UUID    `json:"files,omitzero"` // those that wait
	Criteria       string         `json:"criteria,omitzero"`
	MountWorktrees bool           `json:"mount_worktrees,omitzero"`
	Kind           store.TaskKind `json:"kind,omitzero"`
	Flow           string         `json:"flow,omitzero"`
	Tags           []string       `json:"tags,omitzero"`
	ScheduledAt    *time.Time     `json:"scheduled_at,omitempty"`
	DependsOn      []string       `json:"depends_on,omitzero"` // IDs of tasks
	Project        string         `json:"project,omitzero"`    // empty for the first one
}

// checkText returns why no task can be made of the text, or nil.
func (b *Board) checkText(t taskText) *refusal {
	if strings.TrimSpace(t.Prompt) == "" {
		return &refusal{failure: failTaskPromptMissing}
	}
	if refused := b.checkWorkflow(t.Flow); refused != nil {
		return refused
	}
	return b.checkProject(t.Project)
}

// checkWorkflow returns why a task cannot run a workflow, or nil. An empty one leaves the
// choice to the workspace.
func (h *Handler) checkWorkflow(slug string) *refusal {
	if slug != "" && !h.hasWorkflow(slug) {
		return &refusal{failure: failTaskFlowUnknown, details: map[string]any{"flow": slug}}
	}
	return nil
}

// hasWorkflow reports whether there is a workflow, or the agent of one in which it works alone.
func (h *Handler) hasWorkflow(slug string) bool {
	if agent, alone := flow.AgentOf(slug); alone {
		_, known := h.agentsRegistry().Get(agent)
		return known && !agents.IsHelper(agent)
	}
	_, known := h.flowsRegistry().Get(slug)
	return known
}

// options describes the task to the store, as one of the person asking.
func (t taskText) options(r *http.Request) store.TaskCreateOptions {
	o := store.TaskCreateOptions{
		Prompt:         t.Prompt,
		Criteria:       t.Criteria,
		MountWorktrees: t.MountWorktrees,
		Kind:           t.Kind,
		FlowID:         t.Flow,
		Tags:           t.Tags,
		ScheduledAt:    t.ScheduledAt,
		DependsOn:      t.DependsOn,
		Project:        t.Project,
	}
	setOwner(r.Context(), &o)
	return o
}

// setOwner makes the task one of the person asking. A task without an owner is
// hidden from everyone who works in an organization.
func setOwner(ctx context.Context, o *store.TaskCreateOptions) {
	if p := principalFrom(ctx); p != nil {
		o.CreatedBy, o.OrgID = p.Sub, p.OrgID
	}
}

// refusal is why something that was asked for cannot be used.
type refusal struct {
	failure failure
	cause   error
	details map[string]any
}

// about names the task of a batch that is refused.
func (f *refusal) about(ref string) *refusal {
	if f.details == nil {
		f.details = map[string]any{}
	}
	f.details["ref"] = ref
	return f
}

func (f *refusal) answer(w http.ResponseWriter, r *http.Request) {
	failWith(w, r, f.failure, f.cause, f.details)
}

// checkSettings returns why the settings cannot be used, or nil. It is the only
// place that decides this, for every request that sets them.
func (h *Handler) checkSettings(s taskSettings) *refusal {
	if refused := checkBudget(value(s.Budget)); refused != nil {
		return refused
	}
	byActivity := value(s.SandboxByActivity)
	if !knownHarnesses(value(s.Sandbox), byActivity) {
		return &refusal{failure: failTaskHarnessUnknown}
	}
	if err := h.canRun(harness.Choice{Model: value(s.Model), Harness: value(s.Sandbox)}, byActivity); err != nil {
		return &refusal{failure: failTaskModelUnusable, cause: err}
	}
	for field, patterns := range map[string][]string{
		"custom_pass_patterns": s.CustomPassPatterns, "custom_fail_patterns": s.CustomFailPatterns,
	} {
		for _, p := range patterns {
			if _, err := regexp.Compile(p); err != nil {
				return &refusal{failure: failTaskPattern, cause: err, details: map[string]any{"field": field, "pattern": p}}
			}
		}
	}
	return nil
}

func checkBudget(b store.Budget) *refusal {
	for field, amount := range map[string]float64{
		"budget.minutes": float64(b.Minutes), "budget.cost_usd": b.CostUSD, "budget.tokens": float64(b.Tokens),
	} {
		if amount < 0 || math.IsInf(amount, 0) {
			return &refusal{failure: failTaskSettingRange, details: map[string]any{"field": field, "min": 0}}
		}
	}
	return nil
}

// knownHarnesses reports whether everything that a request names exists. An empty name
// clears a choice.
func knownHarnesses(chosen harness.ID, byActivity map[store.SandboxActivity]harness.ID) bool {
	known := func(id harness.ID) bool {
		id = harness.NormalizeID(string(id))
		return id == "" || id.IsValid()
	}
	for activity, id := range byActivity {
		if !slices.Contains(store.SandboxActivities, activity) || !known(id) {
			return false
		}
	}
	return known(chosen)
}

// apply puts the settings into the options of a new task.
func (s taskSettings) apply(o *store.TaskCreateOptions) {
	o.Budget = value(s.Budget)
	o.ModelOverride = value(s.Model)
	o.Sandbox = value(s.Sandbox)
	o.SandboxByActivity = value(s.SandboxByActivity)
	o.CustomPassPatterns = s.CustomPassPatterns
	o.CustomFailPatterns = s.CustomFailPatterns
}

// edit is the change that the settings make to a task that exists.
func (s taskSettings) edit() store.TaskEdit {
	return store.TaskEdit{
		Model:              s.Model,
		Sandbox:            s.Sandbox,
		SandboxByActivity:  s.SandboxByActivity,
		CustomPassPatterns: s.CustomPassPatterns,
		CustomFailPatterns: s.CustomFailPatterns,
		Budget:             s.Budget,
	}
}

func value[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// checkDependencies returns why a task cannot wait for the given ones, or nil.
// id is the task that waits, and nil when it does not exist yet.
func checkDependencies(ctx context.Context, s *store.Store, id uuid.UUID, dependsOn []string) *refusal {
	about := func(f failure, dep string) *refusal {
		return &refusal{failure: f, details: map[string]any{"dependency": dep}}
	}
	ids := make([]uuid.UUID, 0, len(dependsOn))
	for _, dep := range dependsOn {
		depID, err := uuid.Parse(dep)
		if err != nil {
			return about(failTaskDependencyInvalid, dep)
		}
		if depID == id {
			return about(failTaskDependencyCycle, dep)
		}
		if _, ok := s.FindTask(ctx, principalFrom(ctx), depID); !ok {
			return about(failTaskDependencyUnknown, dep)
		}
		ids = append(ids, depID)
	}
	if id == uuid.Nil || len(ids) == 0 {
		return nil // nothing waits for a task that does not exist
	}
	all := s.ListTasks(ctx, true)
	if i := slices.IndexFunc(ids, func(dep uuid.UUID) bool { return taskReachable(all, dep, id) }); i >= 0 {
		return about(failTaskDependencyCycle, dependsOn[i])
	}
	return nil
}

// taskReachable reports whether target is reachable from start by following
// DependsOn edges (i.e., target is a transitive dependency of start).
// Used to detect cycles before accepting a new dependency edge.
func taskReachable(taskList []store.Task, start, target uuid.UUID) bool {
	adj := make(map[uuid.UUID][]uuid.UUID, len(taskList))
	for _, t := range taskList {
		for _, s := range t.DependsOn {
			if id, err := uuid.Parse(s); err == nil {
				adj[t.ID] = append(adj[t.ID], id)
			}
		}
	}
	visited := make(map[uuid.UUID]bool)
	var dfs func(uuid.UUID) bool
	dfs = func(cur uuid.UUID) bool {
		if cur == target {
			return true
		}
		if visited[cur] {
			return false
		}
		visited[cur] = true
		return slices.ContainsFunc(adj[cur], dfs)
	}
	return dfs(start)
}
