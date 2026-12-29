// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package flow

import (
	"cmp"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/pkg/yamldir"
)

// diskFlow is a flow in its file. Files of an earlier version can have more fields, such as
// agentic, which mean nothing any more.
type diskFlow struct {
	Slug            string     `yaml:"slug"`
	Name            string     `yaml:"name"`
	Description     string     `yaml:"description,omitempty"`
	Dynamic         bool       `yaml:"dynamic,omitempty"`
	Topology        string     `yaml:"topology,omitempty"`
	MaxHandoffDepth int        `yaml:"max_handoff_depth,omitempty"`
	Steps           []diskStep `yaml:"steps"`
}

type diskStep struct {
	AgentSlug         string   `yaml:"agent_slug"`
	Optional          bool     `yaml:"optional,omitempty"`
	InputFrom         string   `yaml:"input_from,omitempty"`
	TaskOnly          bool     `yaml:"task_only,omitempty"`
	RunInParallelWith []string `yaml:"run_in_parallel_with,omitempty"`
	BackTo            string   `yaml:"back_to,omitempty"`
	AtMost            int      `yaml:"at_most,omitempty"`
}

var userFlows = yamldir.Kind[Flow]{Label: "flows", Parse: parseFlow, Reserved: IsBuiltin}

// Dir returns the folder with a person's own workflows, for the one with their settings.
func Dir(config string) string {
	return cmp.Or(strings.TrimSpace(os.Getenv("WALLFACER_FLOWS_DIR")), filepath.Join(config, "flows"))
}

func parseFlow(body []byte) (string, Flow, error) {
	var d diskFlow
	if err := yaml.Unmarshal(body, &d); err != nil {
		return "", Flow{}, err
	}
	f := Flow{
		Slug: d.Slug, Name: d.Name, Description: d.Description,
		Dynamic: d.Dynamic, Topology: Topology(d.Topology), MaxHandoffDepth: d.MaxHandoffDepth,
	}
	for _, s := range d.Steps {
		f.Steps = append(f.Steps, Step(s))
	}
	f.Steps = withoutHelpers(f.Steps)
	if p := f.Check(); p != nil {
		return d.Slug, Flow{}, p
	}
	return d.Slug, f, nil
}

// withoutHelpers leaves out the agents whose work every task gets at its own time. Earlier
// versions had them in the built-in flow, where they did nothing, and so in every copy of it.
func withoutHelpers(steps []Step) []Step {
	helps := func(s Step) bool { return agents.IsHelper(s.AgentSlug) }
	steps = slices.DeleteFunc(steps, helps)
	for i := range steps {
		steps[i].RunInParallelWith = slices.DeleteFunc(steps[i].RunInParallelWith, agents.IsHelper)
		if agents.IsHelper(steps[i].InputFrom) {
			steps[i].InputFrom = ""
		}
	}
	return steps
}

// LoadUserFlows returns the flows defined under dir and the files that define
// none. See [yamldir.Kind.Load].
func LoadUserFlows(dir string) ([]Flow, []yamldir.Problem, error) {
	return userFlows.Load(dir)
}

// WriteUserFlow stores a user-authored flow under dir. See
// [yamldir.Kind.Write].
func WriteUserFlow(dir string, f Flow) error {
	d := diskFlow{
		Slug: f.Slug, Name: f.Name, Description: f.Description,
		Dynamic: f.Dynamic, Topology: string(f.Topology), MaxHandoffDepth: f.MaxHandoffDepth,
	}
	for _, s := range f.Steps {
		d.Steps = append(d.Steps, diskStep(s))
	}
	body, err := yaml.Marshal(d)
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
