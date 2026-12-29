// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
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
	if shop.Name != "Shop" || !slices.Equal(shop.Folders, both) || shop.DataKey != keyOf(both...) || *shop.MaxParallel != 2 || shop.Hooks[hooks.Landing][0].Review != hooks.OneReviewer || shop.CreatedAt == "" {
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

// checkedWorkspaces are those of version 0.8 and of the first form, where a command that had
// to pass before work landed was a part of how a workspace ships.
const checkedWorkspaces = `[
	{"id":"w1","folders":["/a","/b","/c","/d"],"data_key":"k1","name":"Shop","shipping":{"land":"push","check":"make check","release":"tag","command":"make release V={version}"},
		"shipping_of":{
			"/b":{"land":"here","check":"npm test","release":"none","command":""},
			"/c":{"land":"pull","check":"","release":"none","command":""},
			"/d":{"land":"pull","check":"make check","release":"none","command":""}}},
	{"id":"w2","folders":["/a","/b"],"data_key":"k2","shipping":{"land":"here","check":"","release":"none","command":""},
		"shipping_of":{"/b":{"land":"push","check":"go test ./...","release":"none","command":""}}},
	{"id":"w3","folders":["/a"],"data_key":"k3","later":{"field":1}}]`

// hooksAt returns the list that a folder has of its own, or that of its workspace.
func hooksAt(ws workspace.Workspace, folder string, moment hooks.Moment) []hooks.Hook {
	if own, chosen := ws.HooksOf[folder][moment]; chosen {
		return own
	}
	return ws.Hooks[moment]
}

// Every folder has what it had before: the command of its workspace, one of its own, or none.
func TestACheckBecomesAHook(t *testing.T) {
	for from, files := range map[string]map[string]string{
		"version 0.8":    {"workspaces.json": checkedWorkspaces},
		"the first form": {"workspaces.json": checkedWorkspaces, "format.json": `{"format":1}`, "data/format.json": `{"format":1}`},
	} {
		t.Run(from, func(t *testing.T) {
			h := homeWith(t, files).migrated()
			all := h.workspaces()
			type folder struct{ workspace, path string }
			for f, want := range map[folder]string{
				{"w1", "/a"}: "make check", {"w1", "/b"}: "npm test", {"w1", "/c"}: "", {"w1", "/d"}: "make check",
				{"w2", "/a"}: "", {"w2", "/b"}: "go test ./...", {"w3", "/a"}: "",
			} {
				ws := all[slices.IndexFunc(all, func(ws workspace.Workspace) bool { return ws.ID == f.workspace })]
				var runs []string
				for _, hook := range hooksAt(ws, f.path, hooks.Landing) {
					runs = append(runs, hook.Run)
				}
				if is := strings.Join(runs, ", "); is != want {
					t.Errorf("before work lands in %s of %s runs %q, want %q", f.path, f.workspace, is, want)
				}
			}
			if ws := all[0]; ws.Name != "Shop" || ws.Shipping != (shipchoice.Shipping{Land: "push", Release: "tag", Command: "make release V={version}"}) ||
				ws.ShippingOf["/b"].Land != "here" || ws.ShippingOf["/c"].Land != "pull" {
				t.Errorf("the rest of the workspace became %+v", ws)
			}
			if len(all[0].HooksOf) != 2 || all[1].Hooks != nil || all[2].HooksOf != nil {
				t.Errorf("lists that nobody has chosen: %+v", all)
			}
			is := h.read("workspaces.json")
			if strings.Contains(is, `"check"`) || !strings.Contains(is, `"later"`) {
				t.Errorf("the workspaces are\n%s\nwant no check, and what is not known as it was", is)
			}
			if h.read(h.before()+"/workspaces.json") != checkedWorkspaces {
				t.Error("the workspaces from before were not kept as they were")
			}

			// A start that ended before it could say that it is done, and the next one.
			h.write(map[string]string{"format.json": `{"format":1}`})
			if h.migrated(); h.read("workspaces.json") != is {
				t.Errorf("a second time has made\n%s\nof\n%s", h.read("workspaces.json"), is)
			}
		})
	}
}

// Setup commands of the programs of an app, in one folder and in several, and one that two
// programs share.
const workspacesWithSetup = `[
  {"id":"w1","data_key":"0000000000000001","name":"Shop","folders":["/a"],"hooks":{"landing":[{"run":"make check","minutes":5}]},"later":1,"programs":[
    {"name":"web","folder":"/a","within":"web","prepare":" npm ci ","start":"npm run dev","variables":".env"},
    {"name":"docs","folder":"/a","within":"web","prepare":"npm ci","start":"npm run docs","variables":""},
    {"name":"api","folder":"/a","within":"","prepare":"","start":"make run","variables":""}]},
  {"id":"w2","data_key":"0000000000000002","folders":["/a","/b","/c"],"hooks_of":{"/b":{"landing":[]},"/c":{"landing":[{"run":"make"}]}},"programs":[
    {"name":"web","folder":"/b","within":"","prepare":"bundle install","start":"bin/rails server","variables":""},
    {"name":"gone","folder":"/gone","within":"","prepare":"make deps","start":"make run","variables":""}]},
  {"id":"w3","data_key":"0000000000000003","folders":["/a"],"programs":[{"name":"web","folder":"/a","within":"","start":"make run","variables":""}]}
]`

func TestASetupCommandBecomesAHook(t *testing.T) {
	h := homeWith(t, map[string]string{"workspaces.json": workspacesWithSetup, "format.json": `{"format":2}`, "data/format.json": `{"format":2}`}).migrated()
	all := h.workspaces()
	type at struct {
		workspace int
		folder    string
		moment    hooks.Moment
	}
	for a, want := range map[at]string{
		{0, "/a", hooks.Made}: "npm ci in web", {0, "/a", hooks.Landing}: "make check",
		{1, "/a", hooks.Made}: "", {1, "/b", hooks.Made}: "bundle install", {1, "/b", hooks.Landing}: "",
		{1, "/c", hooks.Made}: "", {1, "/c", hooks.Landing}: "make",
		{2, "/a", hooks.Made}: "",
	} {
		var runs []string
		for _, hook := range hooksAt(all[a.workspace], a.folder, a.moment) {
			run := hook.Run
			if hook.Within != "" {
				run += " in " + hook.Within
			}
			runs = append(runs, run)
		}
		if is := strings.Join(runs, ", "); is != want {
			t.Errorf("at %s in %s of workspace %d runs %q, want %q", a.moment, a.folder, a.workspace+1, is, want)
		}
	}
	if web := all[0].Programs; len(web) != 3 || web[0].Start != "npm run dev" || web[0].Variables != ".env" || all[0].Hooks[hooks.Landing][0].Minutes != 5 {
		t.Errorf("the rest of the workspace became %+v", all[0])
	}
	is := h.read("workspaces.json")
	if strings.Contains(is, `"prepare"`) || !strings.Contains(is, `"later"`) {
		t.Errorf("the workspaces are\n%s\nwant no setup command, and what is not known as it was", is)
	}
	h.write(map[string]string{"format.json": `{"format":2}`})
	if h.migrated(); h.read("workspaces.json") != is {
		t.Errorf("a second time has made\n%s\nof\n%s", h.read("workspaces.json"), is)
	}
}

// What has the first form already is not converted into it again.
// Until the fourth form there was a switch for checks that fail and one for reviews.
func TestTwoSwitchesBecomeOne(t *testing.T) {
	list := []map[string]any{{"id": "none"}}
	want := map[string]bool{"none": false}
	for _, repair := range []bool{true, false} {
		for _, revise := range []bool{true, false} {
			id := fmt.Sprint(repair, revise)
			list = append(list, map[string]any{"id": id, "folders": []string{"/a"}, "data_key": "k", "repair": repair, "revise": revise, "autosync": true, "autosubmit": true})
			want[id] = repair || revise
		}
	}
	h := homeWith(t, map[string]string{"format.json": `{"format":3}`, "workspaces.json": inJSON(t, list)}).migrated()
	for _, ws := range h.workspaces() {
		if is := ws.Switches(); (is.Repair != nil && *is.Repair) != want[ws.ID] || ws.ID != "none" && !*is.Autosubmit {
			t.Errorf("%s has %+v", ws.ID, is)
		}
	}
	if file := h.read("workspaces.json"); strings.Contains(file, "revise") || strings.Contains(file, "autosync") {
		t.Errorf("switches that are gone are still there:\n%s", file)
	}
	homeWith(t, map[string]string{"format.json": `{"format":3}`}).migrated() // without any workspace
}

// Version 0.8.0 had seven switches and gave its folder no number. The fourth form had one for the
// host already, and still those for tests and reviews.
func TestEveryEarlierFormHasTheSwitchesOfThePresentOne(t *testing.T) {
	const start = `[{"id":"w1","folders":["/a"],"data_key":"0000000000000001","shipping":{"land":"push","release":"tag","command":""},"autoimplement":true,"autosubmit":false,`
	is := map[string]workspace.Workspace{}
	for from, files := range map[string]map[string]string{
		"0.8.0": {"workspaces.json": start + `"autotest":true,"review":false,"autosync":true,"repair":false,"revise":true}]`},
		"the fourth form": {
			"format.json": `{"format":4}`, "data/format.json": `{"format":4}`,
			"workspaces.json": start + `"autotest":true,"review":false,"repair":true}]`,
		},
	} {
		h := homeWith(t, files).migrated()
		is[from] = h.workspaces()[0]
		if file := h.read("workspaces.json"); strings.Contains(file, "autotest") || strings.Contains(file, "review\":f") || strings.Contains(file, "revise") || strings.Contains(file, "autosync") {
			t.Errorf("from %s, switches that are gone are still there:\n%s", from, file)
		}
		if due, err := migrate.Due(h.Place); err != nil || due {
			t.Errorf("from %s, due = %v, %v after everything was converted", from, due, err)
		}
	}
	if old, main := is["0.8.0"], is["the fourth form"]; !reflect.DeepEqual(old, main) {
		t.Errorf("0.8.0 became\n%+v\nand the fourth form\n%+v", old, main)
	}
	want := workspace.Switches{Autoimplement: new(true), Autosubmit: new(false), Repair: new(true)}
	if ws := is["0.8.0"]; !reflect.DeepEqual(ws.Switches(), want) || !reflect.DeepEqual(ws.Hooks[hooks.Landing], []hooks.Hook{{Review: hooks.OneReviewer}}) {
		t.Errorf("the switches are %+v and the hooks %+v, want Start and Fix, and a review before the merge", ws.Switches(), ws.Hooks)
	}
}

func TestOnlyWhatChangedSinceTheFirstForm(t *testing.T) {
	const task, workspaces = `{"id":"` + aTask + `","prompt":"As it is","sandbox":"claude"}`, `[{"id":"w1","folders":["/a"],"shown_to":"o1"}]`
	h := homeWith(t, map[string]string{
		"format.json": `{"format":1}`, "data/format.json": `{"format":1}`,
		"workspaces.json": workspaces, taskPath + "task.json": task, "github/token.json": "{}",
	}).migrated()
	if h.read("workspaces.json") != workspaces || h.read(taskPath+"task.json") != task || !h.has("github/token.json") {
		t.Errorf("the workspaces are now %s, and the task %s", h.read("workspaces.json"), h.read(taskPath+"task.json"))
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		t.Errorf("due = %v, %v after everything was converted", due, err)
	}
	homeWith(t, map[string]string{"format.json": `{"format":1}`}).migrated() // without any workspace
}
