// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadUserFlows_MissingDirIsNotError(t *testing.T) {
	flows, _, err := LoadUserFlows(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("LoadUserFlows: %v", err)
	}
	if len(flows) != 0 {
		t.Errorf("flows = %v, want empty", flows)
	}
}

func TestLoadUserFlows_ReadsValidYAML(t *testing.T) {
	dir := t.TempDir()
	yaml := `slug: tdd-loop
name: TDD Loop
description: Test first, implement second.
steps:
  - agent_slug: test
  - agent_slug: impl
    input_from: test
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
	if f.Steps[1].InputFrom != "test" {
		t.Errorf("input_from = %q, want test", f.Steps[1].InputFrom)
	}
}

func TestLoadUserFlows_ReadsAgenticDynamicFields(t *testing.T) {
	dir := t.TempDir()
	yaml := `slug: mesh-flow
name: Mesh Flow
agentic: true
dynamic: true
topology: mesh
max_handoff_depth: 4
steps:
  - agent_slug: planner
  - agent_slug: builder
`
	if err := os.WriteFile(filepath.Join(dir, "mesh.yaml"), []byte(yaml), 0o644); err != nil {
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
	if !f.Agentic || !f.Dynamic {
		t.Errorf("agentic=%v dynamic=%v, want both true", f.Agentic, f.Dynamic)
	}
	if f.Topology != TopologyMesh {
		t.Errorf("topology = %q, want mesh", f.Topology)
	}
	if f.MaxHandoffDepth != 4 {
		t.Errorf("max_handoff_depth = %d, want 4", f.MaxHandoffDepth)
	}
}

func TestWriteAndLoadUserFlow_AgenticRoundTrip(t *testing.T) {
	dir := t.TempDir()
	f := Flow{
		Slug:            "mesh-flow",
		Name:            "Mesh Flow",
		Agentic:         true,
		Dynamic:         true,
		Topology:        TopologyMesh,
		MaxHandoffDepth: 3,
		Steps:           []Step{{AgentSlug: "planner"}, {AgentSlug: "builder"}},
	}
	if err := WriteUserFlow(dir, f); err != nil {
		t.Fatalf("WriteUserFlow: %v", err)
	}
	flows, _, err := LoadUserFlows(dir)
	if err != nil {
		t.Fatalf("LoadUserFlows: %v", err)
	}
	if len(flows) != 1 {
		t.Fatalf("flows = %d, want 1", len(flows))
	}
	got := flows[0]
	if !got.Agentic || !got.Dynamic || got.Topology != TopologyMesh || got.MaxHandoffDepth != 3 {
		t.Errorf("round-trip mismatch: %+v", got)
	}
}

func TestNewMergedRegistry_IncludesBuiltinAndUser(t *testing.T) {
	dir := t.TempDir()
	body := "slug: custom-flow\nname: Custom\nsteps:\n  - agent_slug: impl\n"
	if err := os.WriteFile(filepath.Join(dir, "custom.yaml"), []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	reg, err := NewMergedRegistry(dir)
	if err != nil {
		t.Fatalf("NewMergedRegistry: %v", err)
	}
	if _, ok := reg.Get("custom-flow"); !ok {
		t.Error("custom-flow missing")
	}
	if _, ok := reg.Get("implement"); !ok {
		t.Error("built-in implement flow missing")
	}
}

func TestWriteAndDeleteUserFlow_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	f := Flow{
		Slug:  "tdd-loop",
		Name:  "TDD Loop",
		Steps: []Step{{AgentSlug: "test"}, {AgentSlug: "impl"}},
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

func TestIsBuiltin_Flow(t *testing.T) {
	if !IsBuiltin("implement") {
		t.Error("implement should be built-in")
	}
	if IsBuiltin("implement-extended") {
		t.Error("implement-extended should not be built-in")
	}
}

// TestBrokenFlowFile puts a file that cannot become a flow beside a sound one.
// The sound one works, and the registry names the broken file and what is wrong
// with it.
func TestBrokenFlowFile(t *testing.T) {
	const steps = "steps:\n  - agent_slug: impl\n"
	for name, tc := range map[string]struct{ body, want string }{
		"not YAML":           {"slug: [unclosed", "yaml:"},
		"no name":            {"slug: some-flow\n" + steps, "name is required"},
		"no steps":           {"slug: some-flow\nname: N\n", "at least one step"},
		"step without agent": {"slug: some-flow\nname: N\nsteps:\n  - optional: true\n", "missing agent_slug"},
		"agent twice":        {"slug: some-flow\nname: N\n" + steps + "  - agent_slug: impl\n", "duplicate agent_slug"},
		"unknown topology":   {"slug: some-flow\nname: N\ntopology: clique\n" + steps, "topology"},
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
