// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Holds is what GitHub itself keeps people from doing with a repository.
type Holds struct {
	// Pull reports that a branch takes pull requests only.
	Pull bool
	// Merger reports that somebody merges them, because nothing merges by itself.
	Merger bool
	// Approved reports that another person approves them.
	Approved bool
	// Tag reports that not everybody can make a tag. It is nil when GitHub does not say.
	Tag *bool
}

// branchRules asks for what a branch wants of the work that goes into it. A person without
// an administrator's access sees the older protection of a branch only in the first field.
const branchRules = `refUpdateRule { requiredApprovingReviewCount }
	rules(first: 50) { nodes { type parameters { ... on PullRequestParameters { requiredApprovingReviewCount } } } }`

const holdsQuery = `query($owner: String!, $name: String!, $branch: String!, $ref: String!) {
	repository(owner: $owner, name: $name) {
		autoMergeAllowed
		mergeQueue(branch: $branch) { id }
		ref(qualifiedName: $ref) { ` + branchRules + ` }
		rulesets(first: 100, includeParents: true, targets: [TAG]) {
			nodes { enforcement conditions { refName { include exclude } } rules(first: 1, type: CREATION) { nodes { type } } }
		}
	}
}`

type ruleset struct {
	Enforcement string `json:"enforcement"`
	Conditions  struct {
		Ref *struct {
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		} `json:"refName"`
	} `json:"conditions"`
	Rules struct {
		Nodes []struct{} `json:"nodes"`
	} `json:"rules"`
}

// Holds asks what GitHub keeps people from doing with a branch, and with a tag of a name.
func (c *Connection) Holds(ctx context.Context, repo Repo, branch, tag string) (Holds, error) {
	var answer struct {
		Repository *struct {
			AutoMergeAllowed bool        `json:"autoMergeAllowed"`
			MergeQueue       *struct{}   `json:"mergeQueue"`
			Ref              *branchNode `json:"ref"`
			Rulesets         *struct {
				Nodes []ruleset `json:"nodes"`
			} `json:"rulesets"`
		} `json:"repository"`
	}
	err := c.graph(ctx, holdsQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "branch": branch, "ref": "refs/heads/" + branch}, &answer)
	r := answer.Repository
	// Without the rulesets the rest is still true.
	if _, some := errors.AsType[*Partial](err); r == nil || r.Ref == nil || err != nil && !some {
		if err == nil {
			err = ErrNotFound
		}
		return Holds{}, fmt.Errorf("read what %s asks of its branches: %w", repo, err)
	}
	h := Holds{Pull: r.Ref.takesPullsOnly() || r.MergeQueue != nil, Approved: r.Ref.approvals() > 0}
	h.Merger = h.Pull && !r.AutoMergeAllowed && r.MergeQueue == nil
	if r.Rulesets != nil {
		h.Tag = new(slices.ContainsFunc(r.Rulesets.Nodes, func(s ruleset) bool { return s.keeps("refs/tags/" + tag) }))
	}
	return h, nil
}

// keeps reports whether not everybody can make ref.
func (s ruleset) keeps(ref string) bool {
	if s.Enforcement != "ACTIVE" || len(s.Rules.Nodes) == 0 || s.Conditions.Ref == nil {
		return false
	}
	names := func(pattern string) bool {
		if pattern == "~ALL" {
			return true
		}
		// GitHub has the patterns of a shell, in which a star ends at a slash and two do not.
		ok, err := path.Match(strings.ReplaceAll(pattern, "**", "*"), ref)
		return err == nil && ok
	}
	return slices.ContainsFunc(s.Conditions.Ref.Include, names) && !slices.ContainsFunc(s.Conditions.Ref.Exclude, names)
}
