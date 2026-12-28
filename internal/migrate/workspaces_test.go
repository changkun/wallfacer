// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace"
)

func inJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// keyOf is how the folder with the tasks of a group of folders was called.
func keyOf(folders ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(folders, ":")))
	return fmt.Sprintf("%x", sum[:8])
}

func (h home) workspaces() []workspace.Workspace {
	h.Helper()
	all, err := workspace.LoadGroups(h.Config)
	h.must(err)
	return all
}

// A group had its tasks by the paths of its folders. As a workspace it keeps them where they
// are, and tasks whose group has other folders since are found again.
func TestGroupsBecomeWorkspaces(t *testing.T) {
	a, b, lost := t.TempDir(), t.TempDir(), t.TempDir()
	const lostKey, emptyKey, unreadable = "0123456789abcdef", "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"
	h := homeWith(t, map[string]string{
		"workspace-groups.json": inJSON(t, []map[string]any{
			{"name": "Shop", "workspaces": []string{b, " " + a + " ", b}, "max_parallel": 2, "autotest": true},
			{"workspaces": []string{a, b}}, // the same tasks
			{"workspaces": []string{b}},
		}),
		"data/" + keyOf(b) + "/" + aTask + "/task.json":        `{"id":"` + aTask + `","prompt":"Known"}`,
		"data/" + lostKey + "/" + aTask + "/task.json":         inJSON(t, map[string]any{"id": aTask, "prompt": "Lost", "worktree_paths": map[string]string{lost: "/w", filepath.Join(lost, "gone"): "/w2"}}),
		"data/" + emptyKey + "/tmp/note":                       "",
		"data/" + unreadable + "/" + aTask + "/task.json":      "{",
		"data/other-files/" + aTask + "/task.json":             `{"id":"` + aTask + `","prompt":"No workspace"}`,
		"data/" + unreadable + "/" + aTask + "/traces/1.jsonl": "",
	}).migrated()

	all := h.workspaces()
	if len(all) != 4 {
		t.Fatalf("workspaces = %+v, want two groups and two that were lost", all)
	}
	both := []string{a, b}
	slices.Sort(both)
	shop := all[0]
	if shop.Name != "Shop" || !slices.Equal(shop.Folders, both) || shop.DataKey != keyOf(both...) || *shop.MaxParallel != 2 || !*shop.Autotest || shop.CreatedAt == "" {
		t.Errorf("the group became %+v", shop)
	}
	if all[1].DataKey != keyOf(b) || all[1].Dormant {
		t.Errorf("the second group became %+v", all[1])
	}
	if found := all[2]; found.DataKey != lostKey || !found.Dormant || !slices.Equal(found.Folders, []string{lost}) || found.Name != "Recovered 012345" {
		t.Errorf("the lost tasks became %+v", found)
	}
	if found := all[3]; found.DataKey != unreadable || !found.Dormant || len(found.Folders) != 0 {
		t.Errorf("tasks that cannot be read became %+v", found)
	}
	ids := map[string]bool{}
	for _, w := range all {
		ids[w.ID] = true
	}
	if len(ids) != 4 || ids[""] {
		t.Errorf("IDs = %v, want one for each", ids)
	}
	if h.has("workspace-groups.json") || !h.has(h.before()+"/workspace-groups.json") {
		t.Error("the file of the groups was not kept aside")
	}
}

// Somebody who has used a version with workspaces has deleted what is in none of them.
func TestDeletedWorkspacesDoNotComeBack(t *testing.T) {
	h := homeWith(t, map[string]string{
		"workspaces.json": aList,
		"data/bbbbbbbbbbbbbbbb/" + aTask + "/task.json": `{"id":"` + aTask + `","prompt":"Deleted"}`,
	}).migrated()
	if all := h.workspaces(); len(all) != 1 || h.read("workspaces.json") != aList {
		t.Errorf("workspaces = %+v, want the list as it was", all)
	}
}

func TestEarlierWorkspaces(t *testing.T) {
	h := homeWith(t, map[string]string{"workspaces.json": inJSON(t, []map[string]any{
		{"folders": []string{"/a"}, "workspaces": []string{"/old"}, "created_at": "2026-01-02T03:04:05Z", "later": 1},
		{"id": "w2", "folders": []string{"/b"}, "data_key": "k2", "shown_to": "o1"},
	})}).migrated()
	all := h.workspaces()
	if len(all) != 2 {
		t.Fatalf("workspaces = %+v", all)
	}
	if w := all[0]; w.ID == "" || w.DataKey != keyOf("/a") || !slices.Equal(w.Folders, []string{filepath.Clean("/a")}) || w.CreatedAt != "2026-01-02T03:04:05Z" {
		t.Errorf("a workspace without an ID became %+v", w)
	}
	if w := all[1]; w.ID != "w2" || w.DataKey != "k2" || w.Organization != "o1" || !w.Shown {
		t.Errorf("a workspace that an organization sees became %+v", w)
	}
	if is := h.read("workspaces.json"); !strings.Contains(is, `"later"`) || strings.Contains(is, "shown_to") || strings.Contains(is, "/old") {
		t.Errorf("file = %s", is)
	}
}

func TestADamagedListEndsTheStart(t *testing.T) {
	for _, name := range []string{"workspaces.json", "workspace-groups.json"} {
		for _, content := range []string{"[", "[1]", `[{"id":1}]`} {
			h := homeWith(t, map[string]string{name: content})
			if err := migrate.Run(h.Place); err == nil || h.read(name) != content || h.has("format.json") {
				t.Errorf("%s with %s: %v, and it is %s", name, content, err, h.read(name))
			}
		}
	}
	h := homeWith(t, nil)
	h.must(os.Mkdir(h.path("workspaces.json"), 0o755))
	if err := migrate.Run(h.Place); err == nil {
		t.Error("the server starts without its workspaces")
	}
}
