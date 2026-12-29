// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/yamldir"

	"gopkg.in/yaml.v3"
)

// diskAgent is the on-disk YAML shape for a user-authored agent.
// Mirrors the fields on Role; the loader converts it to Role at
// read time so call sites work against the canonical descriptor.
type diskAgent struct {
	Slug               string   `yaml:"slug"`
	Title              string   `yaml:"title"`
	Description        string   `yaml:"description,omitempty"`
	Icon               string   `yaml:"icon,omitempty"`
	PromptTemplateName string   `yaml:"prompt_template_name,omitempty"`
	PromptTmpl         string   `yaml:"prompt_tmpl,omitempty"`
	Capabilities       []string `yaml:"capabilities,omitempty"`
	Multiturn          bool     `yaml:"multiturn,omitempty"`
	Model              string   `yaml:"model,omitempty"`
	Harness            string   `yaml:"harness,omitempty"`
}

var userAgents = yamldir.Kind[Role]{Label: "agents", Parse: parseAgent, Reserved: IsBuiltin}

// Dir returns the folder with a person's own agents, for the one with their settings.
func Dir(config string) string {
	return cmp.Or(strings.TrimSpace(os.Getenv("WALLFACER_AGENTS_DIR")), filepath.Join(config, "agents"))
}

func parseAgent(body []byte) (string, Role, error) {
	var a diskAgent
	if err := yaml.Unmarshal(body, &a); err != nil {
		return "", Role{}, err
	}
	if a.Title == "" {
		return a.Slug, Role{}, errors.New("title is required")
	}
	//nolint:staticcheck // S1016: the two types share fields by design but are distinct — diskAgent is the wire format, Role is the runtime descriptor; keep them explicitly decoupled so a future field split does not silently coerce.
	return a.Slug, Role{
		Slug:               a.Slug,
		Title:              a.Title,
		Description:        a.Description,
		Icon:               a.Icon,
		PromptTemplateName: a.PromptTemplateName,
		PromptTmpl:         a.PromptTmpl,
		Capabilities:       a.Capabilities,
		Multiturn:          a.Multiturn,
		Model:              a.Model,
		Harness:            a.Harness,
	}, nil
}

// LoadUserAgents returns the agents defined under dir and the files that
// define none. See [yamldir.Kind.Load].
func LoadUserAgents(dir string) ([]Role, []yamldir.Problem, error) {
	return userAgents.Load(dir)
}

// WriteUserAgent stores a user-authored agent under dir. See
// [yamldir.Kind.Write].
func WriteUserAgent(dir string, role Role) error {
	//nolint:staticcheck // S1016: see parseAgent — diskAgent stays explicitly distinct from Role.
	body, err := yaml.Marshal(diskAgent{
		Slug:               role.Slug,
		Title:              role.Title,
		Description:        role.Description,
		Icon:               role.Icon,
		PromptTemplateName: role.PromptTemplateName,
		PromptTmpl:         role.PromptTmpl,
		Capabilities:       role.Capabilities,
		Multiturn:          role.Multiturn,
		Model:              role.Model,
		Harness:            role.Harness,
	})
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	return userAgents.Write(dir, role.Slug, body)
}

// DeleteUserAgent removes the agent from dir. See [yamldir.Kind.Remove].
func DeleteUserAgent(dir, slug string) error {
	return userAgents.Remove(dir, slug)
}

// NewMergedRegistry returns the built-in agents and the ones defined under dir.
// A file that defines none, for example because its slug is built in, is logged
// and listed by [Registry.Problems].
func NewMergedRegistry(dir string) (*Registry, error) {
	user, problems, err := LoadUserAgents(dir)
	if err != nil {
		return nil, err
	}
	for _, p := range problems {
		slog.Warn("agents: skipped a file", "path", p.Path, "err", p.Err)
	}
	reg := NewRegistry(slices.Concat(BuiltinAgents, user)...)
	reg.problems = problems
	return reg, nil
}

// IsBuiltin reports whether slug names a built-in agent. Used by
// PUT/DELETE handlers to reject mutations targeting shipped roles.
func IsBuiltin(slug string) bool {
	return slices.ContainsFunc(BuiltinAgents, func(r Role) bool { return r.Slug == slug })
}
