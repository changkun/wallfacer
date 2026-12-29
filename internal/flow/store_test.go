// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadUserFlows_ReadsValidYAML(t *testing.T) {
	dir := t.TempDir()
	yaml := `slug: tdd-loop
name: TDD Loop
description: Test first, implement second.
steps:
  - agent_slug: tester
  - agent_slug: impl
    input_from: tester
`
	if err := os.WriteFile(filepath.Join(dir, "tdd.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	flows, _, err := LoadUserFlows(dir)
	if err != nil {
		t.Fatalf("LoadUserFlows: %v", err)
	}
	if len(flows) != 1 {
		t.Fatalf("flows = %d, want 1", len(flows))
	}
	f := flows[0]
	if f.Slug != "tdd-loop" || len(f.Steps) != 2 {
		t.Errorf("parsed flow mismatch: %+v", f)
	}
	if f.Steps[1].InputFrom != "tester" {
		t.Errorf("input_from = %q, want tester", f.Steps[1].InputFrom)
	}
}

// A file of an earlier version is read as what it says, without what means nothing any more.
func TestLoadUserFlows_OfAnEarlierVersion(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"a.yaml": "slug: mesh-flow\nname: Mesh\nagentic: true\ndynamic: true\ntopology: mesh\nmax_handoff_depth: 4\nsteps:\n  - agent_slug: planner\n  - agent_slug: builder\n",
		"b.yaml": "slug: a-copy\nname: Copy\nsteps:\n  - agent_slug: impl\n  - agent_slug: commit-msg\n    run_in_parallel_with: [title]\n  - agent_slug: title\n" +
			"  - agent_slug: late\n    input_from: title\n    run_in_parallel_with: [oversight]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flows, problems, err := LoadUserFlows(dir)
	if err != nil || len(problems) > 0 {
		t.Fatalf("%v, %v", err, problems)
	}
	want := []Flow{
		{Slug: "mesh-flow", Name: "Mesh", Dynamic: true, Topology: TopologyMesh, MaxHandoffDepth: 4, Steps: []Step{{AgentSlug: "planner"}, {AgentSlug: "builder"}}},
		{Slug: "a-copy", Name: "Copy", Steps: []Step{{AgentSlug: "impl"}, {AgentSlug: "late", RunInParallelWith: []string{}}}},
	}
	if !reflect.DeepEqual(flows, want) {
		t.Errorf("read %+v, want %+v", flows, want)
	}
}

func TestWriteUserFlow_KeepsAllOfIt(t *testing.T) {
	dir := t.TempDir()
	f := Flow{
		Slug: "mesh-flow", Name: "Mesh", Description: "All of it", Dynamic: true, Topology: TopologyMesh, MaxHandoffDepth: 3,
		Steps: []Step{{AgentSlug: "planner"}, {AgentSlug: "judge", Optional: true, InputFrom: "planner", BackTo: "planner", AtMost: 2}, {AgentSlug: "other", TaskOnly: true, RunInParallelWith: []string{"judge"}}},
	}
	if err := WriteUserFlow(dir, f); err != nil {
		t.Fatal(err)
	}
	flows, _, err := LoadUserFlows(dir)
	if err != nil || len(flows) != 1 || !reflect.DeepEqual(flows[0], f) {
		t.Errorf("read %+v, %v, want %+v", flows, err, f)
	}
}

func TestWriteAndDeleteUserFlow_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	f := Flow{
		Slug:  "tdd-loop",
		Name:  "TDD Loop",
		Steps: []Step{{AgentSlug: "tester"}, {AgentSlug: "impl"}},
	}
	if err := WriteUserFlow(dir, f); err != nil {
		t.Fatalf("WriteUserFlow: %v", err)
	}
	flows, _, err := LoadUserFlows(dir)
	if err != nil {
		t.Fatalf("LoadUserFlows: %v", err)
	}
	if len(flows) != 1 || flows[0].Slug != "tdd-loop" {
		t.Fatalf("roundtrip: got %v", flows)
	}
	if err := DeleteUserFlow(dir, "tdd-loop"); err != nil {
		t.Fatalf("DeleteUserFlow: %v", err)
	}
	if err := DeleteUserFlow(dir, "tdd-loop"); err != nil {
		t.Errorf("second delete: %v", err)
	}
}

// TestBrokenFlowFile puts a file that cannot become a flow beside a sound one.
// The sound one works, and the registry names the broken file and what is wrong
// with it.
func TestBrokenFlowFile(t *testing.T) {
	const steps = "steps:\n  - agent_slug: impl\n"
	for name, tc := range map[string]struct{ body, want string }{
		"not YAML":           {"slug: [unclosed", "yaml:"},
		"no name":            {"slug: some-flow\n" + steps, "it has no name"},
		"no steps":           {"slug: some-flow\nname: N\n", "it has no steps"},
		"step without agent": {"slug: some-flow\nname: N\nsteps:\n  - optional: true\n", "step 1: a step has no agent"},
		"agent twice":        {"slug: some-flow\nname: N\n" + steps + "  - agent_slug: impl\n", "an agent has two steps"},
		"unknown topology":   {"slug: some-flow\nname: N\ntopology: clique\n" + steps, "topology"},
		"only helpers":       {"slug: some-flow\nname: N\nsteps:\n  - agent_slug: title\n", "it has no steps"},
		"beside a stranger":  {"slug: some-flow\nname: N\n" + steps + "    run_in_parallel_with: [other]\n", "beside it"},
		"back to itself":     {"slug: some-flow\nname: N\n" + steps + "    back_to: impl\n", "does not come before it"},
		"back too often":     {"slug: some-flow\nname: N\n" + steps + "  - agent_slug: judge\n    back_to: impl\n    at_most: 11\n", "more than 10 times"},
		"fewer than none":    {"slug: some-flow\nname: N\nmax_handoff_depth: -1\n" + steps, "negative"},
		"built-in slug":      {"slug: implement\nname: Shadowed\n" + steps, "built in"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "broken.yaml")
			for file, body := range map[string]string{path: tc.body, filepath.Join(dir, "sound.yaml"): "slug: sound\nname: Sound\n" + steps} {
				if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			reg, err := NewMergedRegistry(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := reg.Get("sound"); !ok {
				t.Error("the sound flow is missing")
			}
			if f, _ := reg.Get("implement"); !f.Builtin {
				t.Errorf("implement = %+v, want the built-in flow", f)
			}
			problems := reg.Problems()
			if len(problems) != 1 || problems[0].Path != path || !strings.Contains(problems[0].Err.Error(), tc.want) {
				t.Errorf("problems = %v, want %q for %s", problems, tc.want, path)
			}
		})
	}
}
