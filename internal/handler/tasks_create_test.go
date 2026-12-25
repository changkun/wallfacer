// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

const completeTask = `"prompt":"build it","criteria":"it runs","timeout":90,"model":"opus",
	"sandbox":"claude","sandbox_by_activity":{"testing":"claude"},"max_cost_usd":2.5,"max_input_tokens":1000,
	"custom_pass_patterns":["ok$"],"custom_fail_patterns":["bad$"],"flow":"implement","tags":["x"]`

func wantCompleteTask(t *testing.T, got *store.Task, dependsOn string) {
	t.Helper()
	if got.Prompt != "build it" || got.Criteria != "it runs" || got.Timeout != 90 || got.ModelOverride == nil ||
		*got.ModelOverride != "opus" || got.Sandbox != harness.Claude ||
		got.SandboxByActivity[store.SandboxActivityTesting] != harness.Claude ||
		got.MaxCostUSD != 2.5 || got.MaxInputTokens != 1000 || got.FlowID != "implement" ||
		!slices.Equal(got.CustomPassPatterns, []string{"ok$"}) || !slices.Equal(got.CustomFailPatterns, []string{"bad$"}) ||
		!slices.Equal(got.Tags, []string{"x"}) || !slices.Equal(got.DependsOn, []string{dependsOn}) {
		t.Errorf("created %+v, want everything that was asked for", got)
	}
}

// One request creates a task with every setting it can have.
func TestTaskRequest_CreateTakesEverySetting(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	first := a.seed(t, store.TaskStatusBacklog, "").String()

	rec := a.do(http.MethodPost, "/api/tasks", `{`+completeTask+`,"depends_on":["`+first+`"]}`)
	wantReply(t, rec, http.StatusCreated, "")
	wantCompleteTask(t, a.task(t, decode[store.Task](t, rec).ID), first)

	rec = a.do(http.MethodPost, "/api/tasks/batch", `{"tasks":[{`+completeTask+`,"depends_on":["`+first+`"]}]}`)
	wantReply(t, rec, http.StatusCreated, "")
	batch := decode[struct {
		Tasks []store.Task `json:"tasks"`
	}](t, rec).Tasks
	wantCompleteTask(t, a.task(t, batch[0].ID), first)
}

// A value that cannot be used is refused the same way by every request that
// sets it, and nothing is created or changed.
func TestTaskRequest_EverySettingIsChecked(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	before := toJSON(t, a.task(t, id))
	for name, tc := range map[string]struct {
		field  string
		status int
		code   string
	}{
		"time below zero":      {`"timeout":-1`, http.StatusUnprocessableEntity, "task_setting_out_of_range"},
		"time over a day":      {`"timeout":1441`, http.StatusUnprocessableEntity, "task_setting_out_of_range"},
		"negative cost":        {`"max_cost_usd":-0.5`, http.StatusUnprocessableEntity, "task_setting_out_of_range"},
		"negative tokens":      {`"max_input_tokens":-1`, http.StatusUnprocessableEntity, "task_setting_out_of_range"},
		"unknown agent":        {`"sandbox":"none"`, http.StatusUnprocessableEntity, "task_harness_unknown"},
		"unknown activity":     {`"sandbox_by_activity":{"cooking":"claude"}`, http.StatusUnprocessableEntity, "task_harness_unknown"},
		"unreadable pattern":   {`"custom_fail_patterns":["("]`, http.StatusBadRequest, "task_pattern_invalid"},
		"dependency no id":     {`"depends_on":["first"]`, http.StatusBadRequest, "task_dependency_invalid"},
		"dependency is gone":   {`"depends_on":["6f1c7b0e-3b1f-4f0c-9f0e-0c8f6f1f2a3b"]`, http.StatusUnprocessableEntity, "task_dependency_unknown"},
		"not a setting at all": {`"colour":"red"`, http.StatusBadRequest, ""},
	} {
		t.Run(name, func(t *testing.T) {
			wantReply(t, a.do(http.MethodPost, "/api/tasks", `{"prompt":"x",`+tc.field+`}`), tc.status, tc.code)
			wantReply(t, a.do(http.MethodPost, "/api/tasks/batch",
				`{"tasks":[{"prompt":"fine"},{"ref":"second","prompt":"x",`+tc.field+`}]}`), tc.status, tc.code)
			wantReply(t, a.patch(id, `{`+tc.field+`}`), tc.status, tc.code)
		})
	}
	wantReply(t, a.do(http.MethodPost, "/api/tasks", `{"prompt":"x","flow":"nowhere"}`),
		http.StatusUnprocessableEntity, `"task_flow_unknown"`)

	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 1 {
		t.Errorf("%d tasks exist (%v), want only the first", len(tasks), err)
	}
	if after := toJSON(t, a.task(t, id)); after != before {
		t.Errorf("the task changed:\n%s\n%s", before, after)
	}
}

// When one task of a batch cannot be saved, none is created.
func TestTaskRequest_BatchIsCreatedWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.b.failSavesAfter(1)
	rec := a.do(http.MethodPost, "/api/tasks/batch", `{"tasks":[{"prompt":"one"},{"prompt":"two"}]}`)
	wantReply(t, rec, http.StatusInternalServerError, `"task_not_saved"`)
	if tasks, err := a.s.ListTasks(t.Context(), true); err != nil || len(tasks) != 0 {
		t.Errorf("%d tasks exist (%v), want none", len(tasks), err)
	}
	if strings.Contains(rec.Body.String(), "store") {
		t.Errorf("the answer speaks of the inside: %s", rec.Body.String())
	}
}
