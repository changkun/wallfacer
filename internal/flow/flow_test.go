// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
)

// TestBuiltinRegistry_ImplementReferencesRealAgents is the cross-
// package sanity check: every AgentSlug on every built-in step must
// resolve in the agents registry. Catches renames on either side
// before they reach runtime.
func TestBuiltinRegistry_ImplementReferencesRealAgents(t *testing.T) {
	agentReg := agents.NewBuiltinRegistry()
	for _, f := range NewBuiltinRegistry().List() {
		for i, s := range f.Steps {
			if _, ok := agentReg.Get(s.AgentSlug); !ok {
				t.Errorf("flow %s step %d references unknown agent %q",
					f.Slug, i, s.AgentSlug)
			}
		}
	}
}

// A slug that names no flow any more stands for the usual one.
func TestRegistry_For(t *testing.T) {
	reg := NewRegistry(append(NewBuiltinRegistry().List(), Flow{Slug: "mine", Steps: []Step{{AgentSlug: "a"}}})...)
	for slug, want := range map[string]string{"mine": "mine", "agent/test": "agent/test", "": Usual, "deleted": Usual} {
		if got := reg.For(slug); got.Slug != want || len(got.Steps) == 0 {
			t.Errorf("%q is %+v, want %q", slug, got, want)
		}
	}
}

// TestRegistry_ListReturnsDeepCopy catches accidental sharing of the
// Steps slice between List output and registry state — mutating a
// returned Flow must not leak back.
func TestRegistry_ListReturnsDeepCopy(t *testing.T) {
	reg := NewBuiltinRegistry()

	list1 := reg.List()
	// Mutate the first list: blank out Steps, drop a RunInParallelWith.
	for i := range list1 {
		list1[i].Slug = "mutated"
		list1[i].Steps = nil
	}

	list2 := reg.List()
	for _, f := range list2 {
		if f.Slug == "mutated" {
			t.Errorf("registry state leaked: got slug %q", f.Slug)
		}
		if f.Slug == "implement" && len(f.Steps) == 0 {
			t.Errorf("registry state leaked: implement's Steps were cleared")
		}
	}

	// Also confirm parallel-with slices aren't aliased: mutating one
	// entry's RunInParallelWith must not affect subsequent calls.
	f1, _ := reg.Get("implement")
	for i := range f1.Steps {
		if len(f1.Steps[i].RunInParallelWith) > 0 {
			f1.Steps[i].RunInParallelWith[0] = "tainted"
		}
	}
	f2, _ := reg.Get("implement")
	for i, s := range f2.Steps {
		for _, p := range s.RunInParallelWith {
			if p == "tainted" {
				t.Errorf("implement Steps[%d].RunInParallelWith aliased: %v", i, s.RunInParallelWith)
			}
		}
	}
}
