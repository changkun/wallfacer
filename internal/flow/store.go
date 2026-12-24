// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"gopkg.in/yaml.v3"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// diskFlow is the on-disk YAML shape for a user-authored flow. It
// mirrors Flow with store-friendly types and a steps array that
// carries every field flow.Step exposes.
type diskFlow struct {
	Slug            string     `yaml:"slug"`
	Name            string     `yaml:"name"`
	Description     string     `yaml:"description,omitempty"`
	Agentic         bool       `yaml:"agentic,omitempty"`
	Dynamic         bool       `yaml:"dynamic,omitempty"`
	Topology        string     `yaml:"topology,omitempty"`
	MaxHandoffDepth int        `yaml:"max_handoff_depth,omitempty"`
	Steps           []diskStep `yaml:"steps"`
}

type diskStep struct {
	AgentSlug         string   `yaml:"agent_slug"`
	Optional          bool     `yaml:"optional,omitempty"`
	InputFrom         string   `yaml:"input_from,omitempty"`
	RunInParallelWith []string `yaml:"run_in_parallel_with,omitempty"`
}

var userFlows = yamldir.Kind[Flow]{Label: "flows", Parse: parseFlow, Reserved: IsBuiltin}

func parseFlow(body []byte) (string, Flow, error) {
	var f diskFlow
	if err := yaml.Unmarshal(body, &f); err != nil {
		return "", Flow{}, err
	}
	if f.Name == "" {
		return f.Slug, Flow{}, errors.New("name is required")
	}
	if len(f.Steps) == 0 {
		return f.Slug, Flow{}, errors.New("at least one step is required")
	}
	// A topology typo would silently default to orchestrator-worker in
	// the agentgraph seam; reject it at load so it doesn't vanish.
	switch Topology(f.Topology) {
	case "", TopologyOrchestratorWorker, TopologyMesh:
	default:
		return f.Slug, Flow{}, fmt.Errorf("topology %q is not one of %q, %q",
			f.Topology, TopologyOrchestratorWorker, TopologyMesh)
	}
	steps := make([]Step, 0, len(f.Steps))
	seenSlugs := make(map[string]bool, len(f.Steps))
	for i, s := range f.Steps {
		if s.AgentSlug == "" {
			return f.Slug, Flow{}, fmt.Errorf("step %d missing agent_slug", i)
		}
		// AgentSlug is the unique key for result wiring and parallel
		// grouping in the engine; duplicates silently clobber each other.
		if seenSlugs[s.AgentSlug] {
			return f.Slug, Flow{}, fmt.Errorf("duplicate agent_slug %q at step %d", s.AgentSlug, i)
		}
		seenSlugs[s.AgentSlug] = true
		//nolint:staticcheck // S1016: diskStep is the wire format, Step is the runtime shape; keep the literal copy explicit.
		steps = append(steps, Step{
			AgentSlug:         s.AgentSlug,
			Optional:          s.Optional,
			InputFrom:         s.InputFrom,
			RunInParallelWith: s.RunInParallelWith,
		})
	}
	return f.Slug, Flow{
		Slug:            f.Slug,
		Name:            f.Name,
		Description:     f.Description,
		Agentic:         f.Agentic,
		Dynamic:         f.Dynamic,
		Topology:        Topology(f.Topology),
		MaxHandoffDepth: f.MaxHandoffDepth,
		Steps:           steps,
	}, nil
}

// LoadUserFlows returns the flows defined under dir and the files that define
// none. See [yamldir.Kind.Load].
func LoadUserFlows(dir string) ([]Flow, []yamldir.Problem, error) {
	return userFlows.Load(dir)
}

// WriteUserFlow stores a user-authored flow under dir. See
// [yamldir.Kind.Write].
func WriteUserFlow(dir string, f Flow) error {
	steps := make([]diskStep, len(f.Steps))
	for i, s := range f.Steps {
		//nolint:staticcheck // S1016: see parseFlow — keep diskStep distinct from Step.
		steps[i] = diskStep{
			AgentSlug:         s.AgentSlug,
			Optional:          s.Optional,
			InputFrom:         s.InputFrom,
			RunInParallelWith: s.RunInParallelWith,
		}
	}
	body, err := yaml.Marshal(diskFlow{
		Slug:            f.Slug,
		Name:            f.Name,
		Description:     f.Description,
		Agentic:         f.Agentic,
		Dynamic:         f.Dynamic,
		Topology:        string(f.Topology),
		MaxHandoffDepth: f.MaxHandoffDepth,
		Steps:           steps,
	})
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	return userFlows.Write(dir, f.Slug, body)
}

// DeleteUserFlow removes the flow from dir. See [yamldir.Kind.Remove].
func DeleteUserFlow(dir, slug string) error {
	return userFlows.Remove(dir, slug)
}

// NewMergedRegistry returns the built-in flows and the ones defined under dir.
// A file that defines none, for example because its slug is built in, is logged
// and listed by [Registry.Problems].
func NewMergedRegistry(dir string) (*Registry, error) {
	user, problems, err := LoadUserFlows(dir)
	if err != nil {
		return nil, err
	}
	for _, p := range problems {
		slog.Warn("flows: skipped a file", "path", p.Path, "err", p.Err)
	}
	reg := NewRegistry(slices.Concat(NewBuiltinRegistry().List(), user)...)
	reg.problems = problems
	return reg, nil
}

// IsBuiltin reports whether slug names a built-in flow.
func IsBuiltin(slug string) bool {
	return slices.ContainsFunc(builtins, func(f Flow) bool { return f.Slug == slug })
}
