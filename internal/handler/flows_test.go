// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"reflect"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// What is saved of a workflow comes back as it was, with the names of its agents.
func TestCreateFlow_KeepsAllOfIt(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	makeJudge(t, h)
	for name, tc := range map[string]struct {
		body string
		want FlowResponse
	}{
		"in order": {
			`{"slug":"checked","name":"Checked","description":"D","steps":[{"agent_slug":"impl"},{"agent_slug":"judge","back_to":"impl","at_most":2,"input_from":"impl","optional":true}]}`,
			FlowResponse{Slug: "checked", Name: "Checked", Description: "D", Steps: []StepResponse{
				{AgentSlug: "impl", AgentName: "Implementation"},
				{AgentSlug: "judge", AgentName: "The Judge", Optional: true, InputFrom: "impl", BackTo: "impl", AtMost: 2},
			}},
		},
		"the task alone": {
			`{"slug":"fresh","name":"Fresh","steps":[{"agent_slug":"impl"},{"agent_slug":"judge","task_only":true}]}`,
			FlowResponse{Slug: "fresh", Name: "Fresh", Steps: []StepResponse{
				{AgentSlug: "impl", AgentName: "Implementation"}, {AgentSlug: "judge", AgentName: "The Judge", TaskOnly: true},
			}},
		},
		"handing on": {
			`{"slug":"mesh","name":"Mesh","dynamic":true,"topology":"mesh","max_handoff_depth":4,"steps":[{"agent_slug":"impl"},{"agent_slug":"judge"}]}`,
			FlowResponse{Slug: "mesh", Name: "Mesh", Dynamic: true, Topology: "mesh", MaxHandoffDepth: 4, Steps: []StepResponse{
				{AgentSlug: "impl", AgentName: "Implementation"}, {AgentSlug: "judge", AgentName: "The Judge"},
			}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			created := callRoute(t, h.api.CreateFlow, http.MethodPost, "/api/flows", tc.body)
			if created.Code != http.StatusCreated {
				t.Fatalf("status %d: %s", created.Code, created.Body)
			}
			read := callRoute(t, h.api.GetFlow, http.MethodGet, "/", "", "slug", tc.want.Slug)
			var got FlowResponse
			if err := json.UnmarshalRead(read.Body, &got, jsonopt.Read); err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("read %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// The workflows that come with the program are those that run, without the agents that work for
// every task.
func TestListFlows_BuiltIn(t *testing.T) {
	t.Parallel()
	h, _ := newTestHandlerWithPrompts(t)
	listed := callRoute(t, h.api.ListFlows, http.MethodGet, "/api/flows", "")
	var got []FlowResponse
	if err := json.UnmarshalRead(listed.Body, &got, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	steps := map[string][]StepResponse{}
	for _, f := range got {
		if !f.Builtin || f.Name == "" || f.Description == "" {
			t.Errorf("%+v is not a workflow of the program that says what it does", f)
		}
		if f.Dynamic != (f.Slug == "implement-in-parts") {
			t.Errorf("the agent of %s can have others do parts of the work: %v", f.Name, f.Dynamic)
		}
		steps[f.Slug] = f.Steps
	}
	alone := []StepResponse{{AgentSlug: "impl", AgentName: "Implementation"}}
	want := map[string][]StepResponse{"implement": alone, "implement-in-parts": alone}
	if !reflect.DeepEqual(steps, want) {
		t.Errorf("steps %+v, want %+v", steps, want)
	}
}
