// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"slices"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// Registry is the merged catalog of built-in and user-authored flows.
type Registry struct {
	order []string
	byKey map[string]Flow

	problems []yamldir.Problem
}

// Problems returns the files in the user's directory that define no flow.
func (r *Registry) Problems() []yamldir.Problem { return slices.Clone(r.problems) }

// NewBuiltinRegistry returns a Registry populated with the embedded
// built-in flows. Each entry is stamped with Builtin=true so callers
// (future: UI, API) can distinguish shipped flows from user ones
// without scanning the list.
func NewBuiltinRegistry() *Registry {
	reg := &Registry{byKey: make(map[string]Flow, len(builtins))}
	for _, f := range builtins {
		f.Builtin = true
		reg.order = append(reg.order, f.Slug)
		reg.byKey[f.Slug] = f
	}
	return reg
}

// NewRegistry returns a Registry populated with the given flows in
// declaration order. Builtin is left at each flow's supplied value —
// callers that want to distinguish user flows from built-ins set it
// themselves.
func NewRegistry(flows ...Flow) *Registry {
	reg := &Registry{byKey: make(map[string]Flow, len(flows))}
	for _, f := range flows {
		reg.order = append(reg.order, f.Slug)
		reg.byKey[f.Slug] = f
	}
	return reg
}

// Get returns a copy of the flow with the given slug, and whether there is one. There is one for
// every agent, see [AgentOf], whether or not the agent exists.
func (r *Registry) Get(slug string) (Flow, bool) {
	if agent, alone := AgentOf(slug); alone {
		return Flow{Slug: slug, Name: agent, Steps: []Step{{AgentSlug: agent}}}, true
	}
	f, ok := r.byKey[slug]
	if !ok {
		return Flow{}, false
	}
	return cloneFlow(f), true
}

// List returns every flow in registration order. The returned slice
// and every Flow within it are deep copies — mutating them does not
// leak back into the registry.
func (r *Registry) List() []Flow {
	out := make([]Flow, 0, len(r.order))
	for _, slug := range r.order {
		out = append(out, cloneFlow(r.byKey[slug]))
	}
	return out
}

// For returns the flow with a slug, and [Usual] when there is none: a task whose flow was
// deleted has one agent do the work.
func (r *Registry) For(slug string) Flow {
	if f, ok := r.Get(slug); ok {
		return f
	}
	return cloneFlow(r.byKey[Usual])
}

// cloneFlow produces a defensive deep copy of a Flow. Used by Get and
// List so callers can mutate the returned value without affecting the
// registry.
func cloneFlow(f Flow) Flow {
	out := f
	if len(f.Steps) > 0 {
		steps := make([]Step, len(f.Steps))
		for i, s := range f.Steps {
			steps[i] = s
			if len(s.RunInParallelWith) > 0 {
				steps[i].RunInParallelWith = slices.Clone(s.RunInParallelWith)
			}
		}
		out.Steps = steps
	}
	return out
}
