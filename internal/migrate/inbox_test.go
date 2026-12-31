// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/automation"
)

func TestSwitchesForIssuesAndErrorsAreForEachSource(t *testing.T) {
	since := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	tracker := func(takes automation.Takes) automation.Inbox {
		of := automation.Source{Takes: takes, Label: "agent"}
		return automation.Inbox{GitHub: of, Linear: of}
	}
	for name, c := range map[string]struct {
		has  string
		want automation.Inbox
	}{
		"neither":            {`"repair":true`, automation.Inbox{}},
		"off, never on":      {`"issues":false`, automation.Inbox{}},
		"issues":             {`"issues":true,"issue_label":"agent"`, tracker(automation.Create)},
		"a label that waits": {`"issues":false,"issue_label":"agent"`, tracker(automation.Off)},
		"errors":             {`"errors_since":"2026-12-20T08:00:00Z"`, automation.Inbox{Errors: automation.Source{Takes: automation.Create, Since: since}}},
	} {
		t.Run(name, func(t *testing.T) {
			h := homeWith(t, map[string]string{
				"format.json": `{"format":5}`, "workspaces.json": `[{"id":"w1","folders":["/a"],"data_key":"k1",` + c.has + `}]`,
			}).migrated()
			if is := h.workspaces()[0].Inbox; is != c.want {
				t.Errorf("the sources are %+v, want %+v", is, c.want)
			}
			is := h.read("workspaces.json")
			for _, name := range []string{`"issues"`, "issue_label", "errors_since"} {
				if strings.Contains(is, name) {
					t.Errorf("the workspace still has %s:\n%s", name, is)
				}
			}
			h.write(map[string]string{"format.json": `{"format":5}`}) // a start that was cut short
			if h.migrated(); h.read("workspaces.json") != is {
				t.Errorf("a second time has made\n%s", h.read("workspaces.json"))
			}
		})
	}
}
