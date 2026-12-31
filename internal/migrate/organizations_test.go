// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/workspace"
)

// The organization of the sign-in with which a workspace was made becomes the one that it belongs
// to, unless it has one.
func TestTheOrganizationOfASignInIsTheOneOfTheWorkspace(t *testing.T) {
	for name, c := range map[string]struct{ has, want string }{
		"made without a sign-in":  {`"name":"a"`, ""},
		"made as a person":        {`"created_by":"alice"`, ""},
		"made for one":            {`"created_by":"alice","org_id":"o1"`, "latere:o1"},
		"it belongs to a team":    {`"org_id":"o1","organization":"https://team.example"`, "https://team.example"},
		"it belongs to nobody":    {`"org_id":"o1","organization":"personal"`, workspace.Personal},
		"an organization of none": {`"org_id":""`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := homeWith(t, map[string]string{
				"format.json": `{"format":6}`, "workspaces.json": `[{"id":"w1","folders":["/a"],"data_key":"k1",` + c.has + `}]`,
			}).migrated()
			if is := h.workspaces()[0].Organization; is != c.want {
				t.Errorf("the workspace belongs to %q, want %q", is, c.want)
			}
			is := h.read("workspaces.json")
			if strings.Contains(is, "org_id") {
				t.Errorf("the workspace has a second organization:\n%s", is)
			}
			h.write(map[string]string{"format.json": `{"format":6}`}) // a start that was cut short
			if h.migrated(); h.read("workspaces.json") != is {
				t.Errorf("a second time has made\n%s", h.read("workspaces.json"))
			}
		})
	}
}
