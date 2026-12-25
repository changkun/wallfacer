// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"slices"
	"testing"
)

// TestReadiness lists when a spec can be sent to the board, and which of its
// dependencies nothing on the board stands for.
func TestReadiness(t *testing.T) {
	task := "0b7f1c1e-0000-4000-8000-000000000001"
	tree := buildTestTree(map[string]*Spec{
		"local/ready.md":   {Status: StatusValidated, DependsOn: []string{"local/done.md", "local/old.md", "local/running.md", "local/gone.md"}},
		"local/blocked.md": {Status: StatusValidated, DependsOn: []string{"local/open.md", "local/open.md", "local/done.md"}},
		"local/draft.md":   {Status: StatusDrafted, DependsOn: []string{"local/open.md"}},
		"local/open.md":    {Status: StatusDrafted},
		"local/done.md":    {Status: StatusComplete},
		"local/old.md":     {Status: StatusArchived},
		"local/running.md": {Status: StatusValidated, DispatchedTaskID: &task},

		"local/parent.md":      {Status: StatusValidated},
		"local/parent/a.md":    {Status: StatusDrafted},
		"local/parent/b.md":    {Status: StatusValidated, DependsOn: []string{"local/parent/a.md", "local/open.md"}},
		"local/drafted.md":     {Status: StatusDrafted},
		"local/drafted/a.md":   {Status: StatusValidated},
		"local/partly.md":      {Status: StatusValidated},
		"local/partly/a.md":    {Status: StatusDrafted},
		"local/partly/done.md": {Status: StatusComplete},
	})
	for path, want := range map[string]Readiness{
		"local/ready.md":   {Dispatchable: true},
		"local/blocked.md": {Dispatchable: true, BlockedBy: []string{"local/open.md"}},
		"local/draft.md":   {BlockedBy: []string{"local/open.md"}},
		"local/done.md":    {},
		"local/old.md":     {},
		"local/running.md": {},
		"local/parent.md":  {Dispatchable: true, BlockedBy: []string{"local/open.md"}},
		"local/drafted.md": {},
		"local/partly.md":  {},
	} {
		got := tree.Readiness(tree.All[path])
		if got.Dispatchable != want.Dispatchable || !slices.Equal(got.BlockedBy, want.BlockedBy) {
			t.Errorf("%s: readiness = %+v, want %+v", path, got, want)
		}
	}
}
