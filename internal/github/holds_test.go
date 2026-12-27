// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"errors"
	"testing"

	"latere.ai/x/wallfacer/internal/github"
)

func TestHolds(t *testing.T) {
	yes, no := new(true), new(false)
	const free = `"autoMergeAllowed": false, "mergeQueue": null, "rulesets": {"nodes": []}, `
	const open = `"autoMergeAllowed": false, "mergeQueue": null, "ref": {"refUpdateRule": null, "rules": {"nodes": []}}, `
	tags := func(enforcement, names, rules string) string {
		return open + `"rulesets": {"nodes": [{"enforcement": "DISABLED"}, {"enforcement": "` + enforcement + `", "conditions": {"refName": ` + names + `}, "rules": {"nodes": [` + rules + `]}}]}`
	}
	const creation = `{"type": "CREATION"}`
	for _, c := range []struct {
		name, repository string
		want             github.Holds
	}{
		{"nothing", free + `"ref": {"refUpdateRule": null, "rules": {"nodes": [{"type": "DELETION", "parameters": null}]}}`, github.Holds{Tag: no}},
		{"pull requests", free + `"ref": {"refUpdateRule": null, "rules": {"nodes": [{"type": "PULL_REQUEST", "parameters": {"requiredApprovingReviewCount": 0}}]}}`, github.Holds{Pull: true, Merger: true, Tag: no}},
		{"an approval", free + `"ref": {"refUpdateRule": null, "rules": {"nodes": [{"type": "PULL_REQUEST", "parameters": {"requiredApprovingReviewCount": 1}}, {"type": "PULL_REQUEST", "parameters": {"requiredApprovingReviewCount": 0}}]}}`, github.Holds{Pull: true, Merger: true, Approved: true, Tag: no}},
		{"an older protection", free + `"ref": {"refUpdateRule": {"requiredApprovingReviewCount": 2}, "rules": {"nodes": []}}`, github.Holds{Pull: true, Merger: true, Approved: true, Tag: no}},
		{"pull requests that merge themselves", `"autoMergeAllowed": true, "rulesets": {"nodes": []}, "ref": {"rules": {"nodes": [{"type": "PULL_REQUEST"}]}}`, github.Holds{Pull: true, Tag: no}},
		{"a merge queue", `"mergeQueue": {"id": "q"}, "rulesets": {"nodes": []}, "ref": {"rules": {"nodes": []}}`, github.Holds{Pull: true, Tag: no}},
		{"all tags", tags("ACTIVE", `{"include": ["~ALL"], "exclude": []}`, creation), github.Holds{Tag: yes}},
		{"tags with such a name", tags("ACTIVE", `{"include": ["refs/tags/v*"], "exclude": []}`, creation), github.Holds{Tag: yes}},
		{"tags with another name", tags("ACTIVE", `{"include": ["refs/tags/nightly-**"], "exclude": []}`, creation), github.Holds{Tag: no}},
		{"all tags but such", tags("ACTIVE", `{"include": ["~ALL"], "exclude": ["refs/tags/v*"]}`, creation), github.Holds{Tag: no}},
		{"tags that are only tried", tags("EVALUATE", `{"include": ["~ALL"], "exclude": []}`, creation), github.Holds{Tag: no}},
		{"tags that nobody deletes", tags("ACTIVE", `{"include": ["~ALL"], "exclude": []}`, ""), github.Holds{Tag: no}},
	} {
		t.Run(c.name, func(t *testing.T) {
			client, asked := graph(t, map[string]string{"repository": `{"data": {"repository": {` + c.repository + `}}}`})
			got, err := client.Holds(t.Context(), tally, "main", "v1.2.0")
			if err != nil {
				t.Fatal(err)
			}
			if got.Pull != c.want.Pull || got.Merger != c.want.Merger || got.Approved != c.want.Approved || got.Tag == nil || *got.Tag != *c.want.Tag {
				t.Errorf("GitHub holds %+v (tags: %v), want %+v (tags: %v)", got, got.Tag != nil && *got.Tag, c.want, *c.want.Tag)
			}
			if ref := (*asked)["ref"]; ref != "refs/heads/main" {
				t.Errorf("it was asked about %v", ref)
			}
		})
	}
}

// TestHolds_WhatIsNotSaid is not taken for a no.
func TestHolds_WhatIsNotSaid(t *testing.T) {
	const forbidden = `"errors": [{"type": "FORBIDDEN", "path": ["repository", "rulesets"], "message": "Resource not accessible by integration"}]`
	client, _ := graph(t, map[string]string{"repository": `{"data": {"repository": {"rulesets": null, "ref": {"rules": {"nodes": [{"type": "PULL_REQUEST"}]}}}}, ` + forbidden + `}`})
	if got, err := client.Holds(t.Context(), tally, "main", "v1"); err != nil || !got.Pull || got.Tag != nil {
		t.Errorf("without the rulesets: %+v, %v", got, err)
	}
	for name, answer := range map[string]string{
		"no repository": `{"data": {"repository": null}, "errors": [{"type": "NOT_FOUND", "path": ["repository"], "message": "Could not resolve"}]}`,
		"no branch":     `{"data": {"repository": {"ref": null}}}`,
	} {
		client, _ := graph(t, map[string]string{"repository": answer})
		if _, err := client.Holds(t.Context(), tally, "main", "v1"); !errors.Is(err, github.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
