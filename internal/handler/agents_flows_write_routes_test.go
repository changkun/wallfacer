// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// definitionRoutes are the routes of one kind of user-written definition.
type definitionRoutes struct {
	kind                     string
	create, update, del, get http.HandlerFunc
	list                     http.HandlerFunc
	dir                      string // folder the definitions are stored in
	valid                    string // a body the server accepts, without the slug
	changed                  string // a second one
	changedText              string // text of the second in the response
}

// definitionKinds returns the agent and the flow routes of one handler.
func definitionKinds(h *Board, dir string) []definitionRoutes {
	return []definitionRoutes{
		{
			kind: "agent", create: h.api.CreateAgent, update: h.api.UpdateAgent, del: h.api.DeleteAgent, get: h.api.GetAgent, list: h.api.ListAgents,
			dir:     filepath.Join(dir, "agents"),
			valid:   `"title":"First","prompt_tmpl":"Do it."`,
			changed: `"title":"Second","prompt_tmpl":"Do it well."`, changedText: `"title":"Second"`,
		},
		{
			kind: "flow", create: h.api.CreateFlow, update: h.api.UpdateFlow, del: h.api.DeleteFlow, get: h.api.GetFlow, list: h.api.ListFlows,
			dir:     filepath.Join(dir, "flows"),
			valid:   `"name":"First","steps":[{"agent_slug":"impl"}]`,
			changed: `"name":"Second","steps":[{"agent_slug":"impl"},{"agent_slug":"judge"}]`, changedText: `"name":"Second"`,
		},
	}
}

// newDefinitionHandler returns a handler that stores agents and flows under the
// returned folder, in which there is one agent already, see makeJudge.
func newDefinitionHandler(t *testing.T) (*Board, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{
		WorktreesDir: t.TempDir(),
		AgentsDir:    filepath.Join(dir, "agents"),
		FlowsDir:     filepath.Join(dir, "flows"),
	})
	// The runner also watches the folders and reloads them on a goroutine of its
	// own. These tests are about the requests, so the watchers are stopped.
	r.Shutdown()
	h := newHandler(t, s, r, dir, nil, nil)
	makeJudge(t, h)
	return h, dir
}

// makeJudge makes an agent for the second step of a flow. The program has only one that can be
// a step.
func makeJudge(t *testing.T, h *Board) {
	t.Helper()
	wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", `{"slug":"judge","title":"The Judge"}`), http.StatusCreated, "")
}

// TestRegistryRoute_Lifecycle creates, changes, reads and deletes one agent and
// one flow. The slug in the address wins over the one in the body.
func TestRegistryRoute_Lifecycle(t *testing.T) {
	t.Parallel()
	h, dir := newDefinitionHandler(t)
	for _, k := range definitionKinds(h, dir) {
		t.Run(k.kind, func(t *testing.T) {
			const slug = "my-own"
			create := `{"slug":"` + slug + `",` + k.valid + `}`
			wantResponse(t, callRoute(t, k.update, http.MethodPut, "/", create, "slug", slug), http.StatusNotFound, k.kind+"_not_found")
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", create), http.StatusCreated, slug)
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", create), http.StatusConflict, k.kind+"_exists")

			rec := callRoute(t, k.update, http.MethodPut, "/", `{"slug":"another",`+k.changed+`}`, "slug", slug)
			wantResponse(t, rec, http.StatusOK, k.changedText)
			rec = callRoute(t, k.get, http.MethodGet, "/", "", "slug", slug)
			wantResponse(t, rec, http.StatusOK, k.changedText)
			if k.kind == "agent" {
				wantResponse(t, rec, http.StatusOK, "Do it well.")
			}
			wantResponse(t, callRoute(t, k.list, http.MethodGet, "/", ""), http.StatusOK, k.changedText)
			wantResponse(t, callRoute(t, k.get, http.MethodGet, "/", "", "slug", "another"), http.StatusNotFound, "")

			wantResponse(t, callRoute(t, k.del, http.MethodDelete, "/", "", "slug", slug), http.StatusNoContent, "")
			wantResponse(t, callRoute(t, k.get, http.MethodGet, "/", "", "slug", slug), http.StatusNotFound, "")
		})
	}
}

// TestRegistryRoute_InvalidDefinitions lists what create and update refuse
// alike. A refused update leaves the stored definition as it was.
func TestRegistryRoute_InvalidDefinitions(t *testing.T) {
	t.Parallel()
	h, dir := newDefinitionHandler(t)
	kinds := definitionKinds(h, dir)
	invalid := map[string][]struct{ body, text string }{
		"agent": {
			{`{"slug":"x-1"}`, "agent_title_missing"},
			{`{"slug":"x-1","title":"T","harness":"other"}`, "agent_harness_unknown"},
		},
		"flow": {
			{`{"slug":"x-1","steps":[{"agent_slug":"impl"}]}`, "flow_name_missing"},
			{`{"slug":"x-1","name":"N"}`, "flow_steps_missing"},
			{`{"slug":"x-1","name":"N","steps":[{}]}`, "flow_step_agent_unknown"},
			{`{"slug":"x-1","name":"N","steps":[{"agent_slug":"nobody"}]}`, "flow_step_agent_unknown"},
			{`{"slug":"x-1","name":"N","steps":[{"agent_slug":"impl","run_in_parallel_with":["judge"]}]}`, "flow_parallel_invalid"},
		},
	}
	for _, k := range kinds {
		t.Run(k.kind, func(t *testing.T) {
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", `{"slug":"Not A Slug",`+k.valid+`}`), http.StatusUnprocessableEntity, k.kind+"_slug_invalid")
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", `{"slug":"kept",`+k.valid+`}`), http.StatusCreated, "")
			kept := callRoute(t, k.get, http.MethodGet, "/", "", "slug", "kept").Body.String()
			for _, tc := range invalid[k.kind] {
				wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", tc.body), http.StatusUnprocessableEntity, tc.text)
				wantResponse(t, callRoute(t, k.update, http.MethodPut, "/", tc.body, "slug", "kept"), http.StatusUnprocessableEntity, tc.text)
			}
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", "{"), http.StatusBadRequest, "invalid_body")
			wantResponse(t, callRoute(t, k.update, http.MethodPut, "/", "{", "slug", "kept"), http.StatusBadRequest, "invalid_body")
			if got := callRoute(t, k.get, http.MethodGet, "/", "", "slug", "kept").Body.String(); got != kept {
				t.Errorf("the refused updates changed it from %s to %s", kept, got)
			}
		})
	}
	wantResponse(t, callRoute(t, h.api.DeleteFlow, http.MethodDelete, "/", "", "slug", "implement"), http.StatusConflict, "flow_built_in")
	// No screen can copy a built-in agent, so the refusal does not offer it.
	for method, route := range map[string]http.HandlerFunc{http.MethodPut: h.api.UpdateAgent, http.MethodDelete: h.api.DeleteAgent} {
		wantResponse(t, callRoute(t, route, method, "/", `{"slug":"impl","title":"Mine"}`, "slug", "impl"), http.StatusConflict, "Add an agent of your own instead.")
	}
}

// TestRegistryRoute_AgentHarness stores an agent for every harness that can run
// one.
func TestRegistryRoute_AgentHarness(t *testing.T) {
	t.Parallel()
	h, _ := newDefinitionHandler(t)
	for _, id := range harness.All() {
		body := `{"slug":"on-` + string(id) + `","title":"T","harness":"` + string(id) + `"}`
		wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", body), http.StatusCreated, `"harness":"`+string(id)+`"`)
	}
}

// TestRegistryRoute_AgentModel stores the model of an agent, and takes it away again.
func TestRegistryRoute_AgentModel(t *testing.T) {
	t.Parallel()
	h, _ := newDefinitionHandler(t)
	wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", `{"slug":"critic","title":"T","model":" opus "}`), http.StatusCreated, `"model":"opus"`)
	wantResponse(t, callRoute(t, h.api.UpdateAgent, http.MethodPut, "/", `{"slug":"critic","title":"T"}`, "slug", "critic"), http.StatusOK, "")
	if rec := callRoute(t, h.api.GetAgent, http.MethodGet, "/", "", "slug", "critic"); strings.Contains(rec.Body.String(), "model") {
		t.Errorf("the agent has still a model: %s", rec.Body)
	}
}

// TestRegistryRoute_ParallelSteps accepts a step that runs next to a sibling
// and returns the link.
func TestRegistryRoute_ParallelSteps(t *testing.T) {
	t.Parallel()
	h, _ := newDefinitionHandler(t)
	body := `{"slug":"both","name":"Both","steps":[{"agent_slug":"impl","run_in_parallel_with":["judge"]},{"agent_slug":"judge"}]}`
	wantResponse(t, callRoute(t, h.api.CreateFlow, http.MethodPost, "/", body), http.StatusCreated, "")
	wantResponse(t, callRoute(t, h.api.GetFlow, http.MethodGet, "/", "", "slug", "both"), http.StatusOK, `"run_in_parallel_with":["judge"]`)
}

// TestRegistryRoute_StepsNameUserAgents gives the steps of a flow the title of
// their agent, whoever wrote it, in every answer that has a flow.
func TestRegistryRoute_StepsNameUserAgents(t *testing.T) {
	t.Parallel()
	h, _ := newDefinitionHandler(t)
	wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", `{"slug":"poet","title":"The Poet"}`), http.StatusCreated, "")
	body := `{"slug":"verse","name":"Verse","steps":[{"agent_slug":"poet"},{"agent_slug":"impl"}]}`
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"create": callRoute(t, h.api.CreateFlow, http.MethodPost, "/", body),
		"update": callRoute(t, h.api.UpdateFlow, http.MethodPut, "/", body, "slug", "verse"),
		"get":    callRoute(t, h.api.GetFlow, http.MethodGet, "/", "", "slug", "verse"),
		"list":   callRoute(t, h.api.ListFlows, http.MethodGet, "/", ""),
	} {
		if got := rec.Body.String(); !strings.Contains(got, `"agent_slug":"poet","agent_name":"The Poet"`) {
			t.Errorf("%s: %s, want the title of the step's agent", name, got)
		}
	}
}

// TestRegistryRoute_AgentInUse keeps an agent as long as a flow has a step for
// it, and names the flow.
func TestRegistryRoute_AgentInUse(t *testing.T) {
	t.Parallel()
	h, _ := newDefinitionHandler(t)
	wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", `{"slug":"poet","title":"The Poet"}`), http.StatusCreated, "")
	wantResponse(t, callRoute(t, h.api.CreateFlow, http.MethodPost, "/", `{"slug":"verse","name":"Verse","steps":[{"agent_slug":"poet"}]}`), http.StatusCreated, "")

	rec := callRoute(t, h.api.DeleteAgent, http.MethodDelete, "/", "", "slug", "poet")
	wantResponse(t, rec, http.StatusConflict, "agent_in_use")
	wantResponse(t, rec, http.StatusConflict, `"flows":["Verse"]`)
	wantResponse(t, callRoute(t, h.api.GetAgent, http.MethodGet, "/", "", "slug", "poet"), http.StatusOK, "The Poet")

	wantResponse(t, callRoute(t, h.api.DeleteFlow, http.MethodDelete, "/", "", "slug", "verse"), http.StatusNoContent, "")
	wantResponse(t, callRoute(t, h.api.DeleteAgent, http.MethodDelete, "/", "", "slug", "poet"), http.StatusNoContent, "")
}

// TestRegistryRoute_BrokenFile has one file the server cannot read. Everything
// else can be created, changed and deleted, the broken file is reported by name
// and is not overwritten, and it can be deleted.
func TestRegistryRoute_BrokenFile(t *testing.T) {
	t.Parallel()
	h, dir := newDefinitionHandler(t)
	for _, k := range definitionKinds(h, dir) {
		t.Run(k.kind, func(t *testing.T) {
			broken := filepath.Join(k.dir, "broken.yaml")
			if err := os.MkdirAll(k.dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(broken, []byte("slug: [unclosed"), 0o644); err != nil {
				t.Fatal(err)
			}
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", `{"slug":"own",`+k.valid+`}`), http.StatusCreated, "")
			wantResponse(t, callRoute(t, k.update, http.MethodPut, "/", `{"slug":"own",`+k.changed+`}`, "slug", "own"), http.StatusOK, k.changedText)
			wantResponse(t, callRoute(t, k.get, http.MethodGet, "/", "", "slug", "own"), http.StatusOK, k.changedText)
			wantResponse(t, callRoute(t, k.del, http.MethodDelete, "/", "", "slug", "own"), http.StatusNoContent, "")

			problems := callRoute(t, h.api.ListDefinitionProblems, http.MethodGet, "/", "")
			wantResponse(t, problems, http.StatusOK, `{"kind":"`+k.kind+`","file":"broken.yaml","reason":"yaml: `)

			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", `{"slug":"broken",`+k.valid+`}`), http.StatusConflict, k.kind+"_file_taken")
			if got, err := os.ReadFile(broken); err != nil || string(got) != "slug: [unclosed" {
				t.Errorf("the broken file is %q (err %v), want it unchanged", got, err)
			}
			wantResponse(t, callRoute(t, k.del, http.MethodDelete, "/", "", "slug", "broken"), http.StatusNoContent, "")
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", `{"slug":"broken",`+k.valid+`}`), http.StatusCreated, "")
			if problems := callRoute(t, h.api.ListDefinitionProblems, http.MethodGet, "/", "").Body.String(); problems != "[]\n" {
				t.Errorf("problems = %s, want none", problems)
			}
		})
	}
}

// TestRegistryRoute_StorageFailures reports a definition that cannot be removed
// and, once the folder is no folder at all, one that cannot be stored.
func TestRegistryRoute_StorageFailures(t *testing.T) {
	t.Parallel()
	h, dir := newDefinitionHandler(t)
	for _, k := range definitionKinds(h, dir) {
		t.Run(k.kind, func(t *testing.T) {
			own := `{"slug":"own",` + k.valid + `}`
			wantResponse(t, callRoute(t, k.create, http.MethodPost, "/", own), http.StatusCreated, "")

			replaceWithDir(t, filepath.Join(k.dir, "own.yaml"))
			if rec := callRoute(t, k.del, http.MethodDelete, "/", "", "slug", "own"); rec.Code != http.StatusInternalServerError {
				t.Errorf("delete of a file that cannot be removed = %d, want 500", rec.Code)
			}
			replaceWithFile(t, k.dir)
			if rec := callRoute(t, k.create, http.MethodPost, "/", strings.Replace(own, "own", "later", 1)); rec.Code != http.StatusInternalServerError {
				t.Errorf("create without a folder = %d, want 500", rec.Code)
			}
			if rec := callRoute(t, k.update, http.MethodPut, "/", own, "slug", "own"); rec.Code != http.StatusInternalServerError {
				t.Errorf("update without a folder = %d, want 500", rec.Code)
			}
		})
	}
}

// TestAgentIcon_StaysWithTheAgent checks that the icon a person chose is in the file of the
// agent and comes back with it, and that one without an icon has none.
func TestAgentIcon_StaysWithTheAgent(t *testing.T) {
	t.Parallel()
	h, dir := newDefinitionHandler(t)
	wantResponse(t, callRoute(t, h.api.CreateAgent, http.MethodPost, "/", `{"slug":"hunter","title":"Hunter","icon":"bug"}`), http.StatusCreated, `"icon":"bug"`)
	wantResponse(t, callRoute(t, h.api.ListAgents, http.MethodGet, "/", ""), http.StatusOK, `"slug":"hunter","title":"Hunter","icon":"bug"`)
	if file, err := os.ReadFile(filepath.Join(dir, "agents", "hunter.yaml")); err != nil || !strings.Contains(string(file), "icon: bug\n") {
		t.Errorf("the file of the agent is %q, %v", file, err)
	}
	wantResponse(t, callRoute(t, h.api.UpdateAgent, http.MethodPut, "/", `{"title":"Hunter"}`, "slug", "hunter"), http.StatusOK, `"title":"Hunter","multiturn"`)
}
