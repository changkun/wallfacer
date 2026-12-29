// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// A Reason is what was found in a repository that speaks for a choice.
//
//ts:export ShippingReason
type Reason string

// The reasons for a proposal.
const (
	BecausePullOnly Reason = "pull_only" // the host takes pull requests only
	BecauseQueue    Reason = "queue"     // the branch has a merge queue
	BecauseTags     Reason = "tags"      // it has version tags
	BecauseDeploys  Reason = "deploys"   // the host deploys what lands
	// BecauseOrganization is for the whole workspace: the organization ships like this.
	BecauseOrganization Reason = "organization"
)

// A Proposal is how a repository says that it ships, where that differs from what
// is chosen for it. It changes nothing until a person takes it. One without a folder is
// for the whole workspace.
//
//ts:export ShippingProposal
type Proposal struct {
	Folder   string              `json:"folder"`
	Name     string              `json:"name"`
	Shipping shipchoice.Shipping `json:"shipping"`
	// Check is a command to run before work lands, in addition to the hooks that are there.
	Check   string   `json:"check,omitempty"`
	Reasons []Reason `json:"reasons"`
}

// ProposeOfOrganization compares what is chosen for a workspace, and what runs in it before
// work lands, with how its organization ships.
func ProposeOfOrganization(chosen shipchoice.Shipping, landing []hooks.Hook, way shipchoice.Suggested) (Proposal, bool) {
	p := Proposal{Shipping: way.Over(chosen), Reasons: []Reason{BecauseOrganization}}
	if !slices.ContainsFunc(landing, func(h hooks.Hook) bool { return h.Run == way.Check }) {
		p.Check = way.Check
	}
	return p, p.Shipping != chosen || p.Check != ""
}

// Propose compares what is chosen for the repository with what is found in it.
func (s Source) Propose(ctx context.Context, chosen shipchoice.Shipping) (Proposal, bool) {
	p := Proposal{Folder: s.Folder, Name: s.Name, Shipping: chosen}
	rules := s.Known.State.Rules
	switch {
	case chosen.Land.ByPull():
	case rules.Queue:
		p.Shipping.Land, p.Reasons = shipchoice.LandPullAuto, append(p.Reasons, BecauseQueue)
	case rules.Pull:
		p.Shipping.Land, p.Reasons = shipchoice.LandPull, append(p.Reasons, BecausePullOnly)
	}
	tagged := len(s.History.Releases) > 0
	switch {
	case tagged && s.tagStartsWorkflow(ctx):
		p.Shipping.Release, p.Reasons = shipchoice.ReleaseTag, append(p.Reasons, BecauseTags)
	case s.deploysWhatLands():
		p.Shipping.Release, p.Reasons = shipchoice.ReleaseLanding, append(p.Reasons, BecauseDeploys)
	// Without a workflow the tags are weaker than what a person has chosen: something else can
	// make them with every merge.
	case tagged && (chosen.Release == "" || chosen.Release == shipchoice.ReleaseNone):
		p.Shipping.Release, p.Reasons = shipchoice.ReleaseTag, append(p.Reasons, BecauseTags)
	}
	return p, p.Shipping != chosen
}

// deploysWhatLands reports whether most of the last commits were deployed.
func (s Source) deploysWhatLands() bool {
	const looked = 5
	commits := s.Known.State.Commits
	if len(commits) < looked {
		return false
	}
	deployed := 0
	for _, c := range commits[:looked] {
		for _, d := range s.Known.State.Deployments {
			if d.Commit == c.Hash {
				deployed++
				break
			}
		}
	}
	return deployed > looked/2
}

// tagStartsWorkflow reports whether a workflow of the branch starts with a tag.
func (s Source) tagStartsWorkflow(ctx context.Context) bool {
	const dir = ".github/workflows/"
	git := func(args ...string) string {
		out, err := cmdexec.Git(s.Folder, args...).WithContext(ctx).Output()
		if err != nil {
			return "" // a repository without workflows, or a branch only here
		}
		return out
	}
	return slices.ContainsFunc(strings.Fields(git("ls-tree", "--name-only", s.Sent, dir)), func(file string) bool {
		ext := path.Ext(file)
		return (ext == ".yml" || ext == ".yaml") && startsWithTag(git("show", s.Sent+":"+file))
	})
}

// startsWithTag reports whether a workflow names tags among what starts it. One
// that starts with each push says nothing about releases.
func startsWithTag(workflow string) bool {
	var w struct {
		On yaml.Node `yaml:"on"`
	}
	if yaml.Unmarshal([]byte(workflow), &w) != nil {
		return false
	}
	var on struct {
		Push struct {
			Tags yaml.Node `yaml:"tags"`
		} `yaml:"push"`
	}
	return w.On.Decode(&on) == nil && !on.Push.Tags.IsZero()
}
