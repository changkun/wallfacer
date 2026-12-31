// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskBatchSize = failure.New(failure.Invalid, "task_batch_size",
		"A batch must have 1 to 50 tasks.")
	failTaskBatchReference = failure.New(failure.Invalid, "task_batch_reference_taken",
		"Two tasks of the batch have the same reference.")
)

const maxBatchTasks = 50

// batchTaskInput describes a single task in a BatchCreateTasks request.
type batchTaskInput struct {
	core.TaskText
	core.TaskSettings

	// Ref is a name for the task within the batch, for others to depend on.
	Ref string `json:"ref,omitzero"`
	// DependsOnRefs holds references of the batch and IDs of existing tasks.
	DependsOnRefs  []string `json:"depends_on_refs,omitzero"`
	SpecSourcePath string   `json:"spec_source_path,omitzero"`
}

// batchCreateRequest is the JSON body of POST …/tasks/batch.
type batchCreateRequest struct {
	Tasks []batchTaskInput `json:"tasks"`
	// Start has an agent begin with each of them, now or when there is room for it. What a task
	// depends on does not hold it up then, as with any start by a person.
	Start bool `json:"start,omitzero"`
}

// batchCreateResponse has the created tasks in the order they were sent.
type batchCreateResponse struct {
	Tasks   []store.Task      `json:"tasks"`
	RefToID map[string]string `json:"ref_to_id"`
}

// label names the task in a refusal: its reference, or its place in the batch.
func (t batchTaskInput) label(i int) string {
	if t.Ref != "" {
		return t.Ref
	}
	return "<index " + strconv.Itoa(i) + ">"
}

// BatchCreateTasks creates several tasks that may depend on each other, all of
// them or none. Every check runs before anything is stored; details.ref of a
// refusal names the task it is about.
func (b *Board) BatchCreateTasks(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[batchCreateRequest](w, r)
	if !ok {
		return
	}
	if len(req.Tasks) == 0 || len(req.Tasks) > maxBatchTasks {
		fail(w, r, failTaskBatchSize, nil)
		return
	}
	s := b.Store

	order, refused := b.checkBatch(r, s, req.Tasks)
	if refused != nil {
		refuse(w, r, refused)
		return
	}

	ids := make([]uuid.UUID, len(req.Tasks))
	byRef := map[string]string{}
	for i, t := range req.Tasks {
		ids[i] = uuid.New()
		if t.Ref != "" {
			byRef[t.Ref] = ids[i].String()
		}
	}
	opts := make([]store.TaskCreateOptions, 0, len(order))
	for _, i := range order {
		t := req.Tasks[i]
		o := t.Options(r.Context())
		t.Apply(&o)
		o.ID, o.SpecSourcePath = ids[i], t.SpecSourcePath
		if o.Files, refused = b.ChosenFiles(t.Files, "", nil); refused != nil {
			refuse(w, r, refused.About(t.label(i)))
			return
		}
		o.DependsOn = nil
		for _, dep := range t.dependencies() {
			if id, ok := byRef[dep]; ok {
				dep = id
			}
			o.DependsOn = append(o.DependsOn, dep)
		}
		opts = append(opts, o)
	}
	created, err := b.MakeTasks(r.Context(), store.TriggerUser, core.WhenMade(req.Start), opts...)
	if err != nil {
		fail(w, r, core.FailTaskNotSaved, err)
		return
	}

	resp := batchCreateResponse{Tasks: make([]store.Task, len(order)), RefToID: byRef}
	for n, i := range order {
		resp.Tasks[i] = created[n]
	}
	reply.JSON(w, http.StatusCreated, resp)
}

// dependencies returns what the task waits for: references and IDs.
func (t batchTaskInput) dependencies() []string {
	return append(append([]string(nil), t.DependsOnRefs...), t.DependsOn...)
}

// checkBatch returns the order in which to create the tasks, each after those
// it depends on, or why they cannot be created.
func (b *Board) checkBatch(r *http.Request, s *store.Store, tasks []batchTaskInput) ([]int, *core.Refusal) {
	byRef := map[string]int{}
	for i, t := range tasks {
		if t.Ref == "" {
			continue
		}
		if _, taken := byRef[t.Ref]; taken {
			return nil, &core.Refusal{Failure: failTaskBatchReference, Details: map[string]any{"ref": t.Ref}}
		}
		byRef[t.Ref] = i
	}

	waiting := make([]int, len(tasks))   // how many of the batch each waits for
	waiters := make([][]int, len(tasks)) // which of the batch wait for each
	for i, t := range tasks {
		if refused := cmp.Or(b.CheckText(t.TaskText), b.CheckSettings(t.TaskSettings)); refused != nil {
			return nil, refused.About(t.label(i))
		}
		var existing []string
		for _, dep := range t.dependencies() {
			if j, ok := byRef[dep]; ok {
				waiting[i]++
				waiters[j] = append(waiters[j], i)
			} else {
				existing = append(existing, dep)
			}
		}
		if refused := core.CheckDependencies(r.Context(), s, uuid.Nil, existing); refused != nil {
			return nil, refused.About(t.label(i))
		}
	}

	order := make([]int, 0, len(tasks))
	for i, n := range waiting {
		if n == 0 {
			order = append(order, i)
		}
	}
	for next := 0; next < len(order); next++ {
		for _, i := range waiters[order[next]] {
			if waiting[i]--; waiting[i] == 0 {
				order = append(order, i)
			}
		}
	}
	if len(order) < len(tasks) {
		var cycle []string
		for i, t := range tasks {
			if waiting[i] > 0 {
				cycle = append(cycle, t.label(i))
			}
		}
		return nil, &core.Refusal{Failure: core.FailTaskDependencyCycle, Details: map[string]any{"cycle": cycle}}
	}
	return order, nil
}
