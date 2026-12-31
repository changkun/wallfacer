// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"cmp"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

func (m *migration) workspacesFile() string { return filepath.Join(m.Config, "workspaces.json") }

// convertWorkspaces gives every workspace an ID and a place for its tasks. The first versions
// had groups of folders in a file of its own, and found the tasks by the paths of the folders.
func (m *migration) convertWorkspaces() error {
	groups := filepath.Join(m.Config, "workspace-groups.json")
	err := m.changeWorkspaces(nameWorkspace)
	if errors.Is(err, fs.ErrNotExist) {
		err = m.workspacesOf(groups)
	}
	if err != nil {
		return err
	}
	return m.config.move(groups)
}

// changeWorkspaces has change look at each workspace, and writes the file when one of them
// has changed.
func (m *migration) changeWorkspaces(change func(workspace *record, was earlierWorkspace)) error {
	raw, err := wholefile.Read(m.workspacesFile())
	if err != nil {
		return err
	}
	all, err := readWorkspaces(raw, change)
	if err != nil {
		return fmt.Errorf("read %s: %w", m.workspacesFile(), err)
	}
	if !slices.ContainsFunc(all, func(w *record) bool { return w.changed }) {
		return nil
	}
	is, err := listOf(all)
	if err != nil {
		return err
	}
	return m.config.replace(m.workspacesFile(), is)
}

// earlierWorkspace has the fields of a workspace that are looked at.
type earlierWorkspace struct {
	ID         string            `json:"id"`
	Folders    []string          `json:"folders"`
	Workspaces []string          `json:"workspaces"` // its folders
	DataKey    string            `json:"data_key"`
	ShownTo    string            `json:"shown_to"` // the organization whose members see it
	Shipping   map[string]string `json:"shipping"`
	// ShippingOf is that of the folders with a choice of their own.
	ShippingOf map[string]map[string]string `json:"shipping_of"`
	// Programs are how the app starts, Hooks what runs at a moment, and HooksOf that of the
	// folders with a choice of their own.
	Programs []map[string]jsontext.Value            `json:"programs"`
	Hooks    map[string][]jsontext.Value            `json:"hooks"`
	HooksOf  map[string]map[string][]jsontext.Value `json:"hooks_of"`
	// Revise was the switch for what reviewers write, beside the one for checks that fail.
	Revise bool `json:"revise"`
	// Autotest and Review were switches, and Workflow is what a new task runs.
	Autotest bool   `json:"autotest"`
	Review   bool   `json:"review"`
	Workflow string `json:"workflow"`
	// Issues was the switch that made a task of each issue with the label IssueLabel, and
	// ErrorsSince is since when each new error in production became one.
	Issues      bool   `json:"issues"`
	IssueLabel  string `json:"issue_label"`
	ErrorsSince string `json:"errors_since"`
	// OrgID is the organization of the sign-in with which the workspace was made, and who worked
	// for another one did not see it. Organization says to which one it belongs.
	OrgID        string `json:"org_id"`
	Organization string `json:"organization"`
}

func readWorkspaces(raw []byte, change func(*record, earlierWorkspace)) ([]*record, error) {
	var each []jsontext.Value
	if err := json.Unmarshal(raw, &each, jsonopt.Read); err != nil {
		return nil, err
	}
	var all []*record
	for _, one := range each {
		var was earlierWorkspace
		w, err := parse(one, &was)
		if err != nil {
			return nil, err
		}
		change(w, was)
		all = append(all, w)
	}
	return all, nil
}

func listOf(all []*record) ([]byte, error) {
	list := []map[string]jsontext.Value{}
	for _, r := range all {
		if r.fault != nil {
			return nil, r.fault
		}
		list = append(list, r.fields)
	}
	return json.Marshal(list, jsonopt.Write, jsontext.WithIndent("  "))
}

func nameWorkspace(w *record, was earlierWorkspace) {
	folders := was.Folders
	if len(folders) == 0 && len(was.Workspaces) > 0 {
		folders = cleaned(was.Workspaces)
		w.set("folders", folders)
	}
	if was.ID == "" {
		w.set("id", uuid.NewString())
	}
	if was.DataKey == "" {
		w.set("data_key", keyOfFolders(folders))
	}
	if was.ShownTo != "" {
		w.set("organization", was.ShownTo)
		w.set("shown", true)
	}
	w.drop("workspaces", "shown_to")
}

func cleaned(folders []string) []string {
	var paths []string
	for _, folder := range folders {
		if folder = strings.TrimSpace(folder); folder != "" {
			paths = append(paths, filepath.Clean(folder))
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// keyOfFolders returns the name of the folder that has the tasks of a group of folders.
func keyOfFolders(folders []string) string {
	sum := sha256.Sum256([]byte(strings.Join(slices.Sorted(slices.Values(folders)), ":")))
	return fmt.Sprintf("%x", sum[:8])
}

// workspacesOf makes workspaces of the groups in a file, and of the tasks that belong to none
// of them, because the folders of their group have changed since.
func (m *migration) workspacesOf(file string) error {
	raw, err := wholefile.Read(file)
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = []byte("[]"), nil
	}
	if err != nil {
		return err
	}
	known := map[string]bool{}
	now := time.Now().UTC().Format(time.RFC3339)
	all, err := readWorkspaces(raw, func(w *record, was earlierWorkspace) {
		nameWorkspace(w, was)
		w.set("created_at", now)
		w.set("updated_at", now)
	})
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	// Two groups of the same folders had the same tasks.
	all = slices.DeleteFunc(all, func(w *record) bool {
		key := string(w.fields["data_key"])
		defer func() { known[key] = true }()
		return known[key]
	})
	lost, err := m.lostTasks(func(key string) bool { return known[`"`+key+`"`] })
	if err != nil {
		return err
	}
	for _, key := range slices.Sorted(maps.Keys(lost)) {
		w := &record{fields: map[string]jsontext.Value{}}
		for name, value := range map[string]any{
			"id": uuid.NewString(), "name": "Recovered " + key[:6], "folders": lost[key], "data_key": key, "dormant": true,
			"created_at": now, "updated_at": now,
		} {
			w.set(name, value)
		}
		all = append(all, w)
	}
	if len(all) == 0 {
		return nil
	}
	is, err := listOf(all)
	if err != nil {
		return err
	}
	return wholefile.Write(m.workspacesFile(), is, 0o644)
}

// dataKey is how the folders with the tasks of a workspace are called.
var dataKey = regexp.MustCompile(`^[0-9a-f]{16}$`)

// lostTasks returns the folders with tasks that no workspace has, by their names, with the
// folders that the tasks worked in.
func (m *migration) lostTasks(isKnown func(key string) bool) (map[string][]string, error) {
	dirs, err := foldersIn(m.Data)
	if err != nil {
		return nil, err
	}
	lost := map[string][]string{}
	for _, dir := range dirs {
		key := filepath.Base(dir)
		if !dataKey.MatchString(key) || isKnown(key) {
			continue
		}
		tasks, err := foldersIn(dir)
		if err != nil {
			return nil, err
		}
		worked, used := map[string]bool{}, false
		for _, task := range tasks {
			raw, err := wholefile.Read(filepath.Join(task, taskFile))
			if err != nil {
				continue
			}
			used = true
			var was struct {
				Worktrees map[string]string `json:"worktree_paths"`
			}
			if json.Unmarshal(raw, &was, jsonopt.Read) != nil {
				continue
			}
			for folder := range was.Worktrees {
				if info, err := os.Stat(folder); err == nil && info.IsDir() {
					worked[folder] = true
				}
			}
		}
		if used {
			lost[key] = cleaned(slices.Collect(maps.Keys(worked)))
			logger.Main.Info("found tasks that belong to no workspace", "folder", dir)
		}
	}
	return lost, nil
}

// convertChecks makes hooks of the commands that had to pass before work landed. In the first
// form they were a part of how a workspace ships.
func (m *migration) convertChecks() error {
	err := m.changeWorkspaces(hookCheck)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func hookCheck(w *record, was earlierWorkspace) {
	all, had := was.Shipping["check"]
	delete(was.Shipping, "check")
	if had {
		w.set("shipping", was.Shipping)
	}
	if all != "" {
		w.set("hooks", hooksOf(all))
	}
	own := map[string]any{}
	for folder, shipping := range was.ShippingOf {
		// One without a check had none, although the workspace has one.
		if check := shipping["check"]; check != all {
			own[folder] = hooksOf(check)
		}
		_, one := shipping["check"]
		had = had || one
		delete(shipping, "check")
	}
	if had && len(was.ShippingOf) > 0 {
		w.set("shipping_of", was.ShippingOf)
	}
	if len(own) > 0 {
		w.set("hooks_of", own)
	}
}

// hooksOf returns what runs a command before work lands, or nothing for none.
func hooksOf(command string) map[string][]map[string]string {
	landing := []map[string]string{}
	if command != "" {
		landing = append(landing, map[string]string{"run": command})
	}
	return map[string][]map[string]string{"landing": landing}
}

// convertSetups makes hooks of the setup commands that the programs of an app had, which ran
// before the first start in each working copy.
func (m *migration) convertSetups() error {
	err := m.changeWorkspaces(hookSetup)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func hookSetup(w *record, was earlierWorkspace) {
	made := map[string][]map[string]string{} // by folder
	had := false
	for _, program := range was.Programs {
		field := func(name string) (text string) {
			if json.Unmarshal(program[name], &text, jsonopt.Read) != nil {
				return "" // not there, or nothing that could have run
			}
			return strings.TrimSpace(text)
		}
		folder, hook := field("folder"), map[string]string{"run": field("prepare")}
		if within := field("within"); within != "" {
			hook["within"] = within
		}
		// Two programs of one folder shared what the command had done.
		if hook["run"] != "" && slices.Contains(was.Folders, folder) &&
			!slices.ContainsFunc(made[folder], func(other map[string]string) bool { return maps.Equal(other, hook) }) {
			made[folder] = append(made[folder], hook)
		}
		_, one := program["prepare"]
		had = had || one
		delete(program, "prepare")
	}
	if had {
		w.set("programs", was.Programs)
	}
	switch {
	case len(made) == 0:
	case len(was.Folders) == 1:
		w.set("hooks", withMade(was.Hooks, made[was.Folders[0]]))
	default:
		of := map[string]any{}
		for folder, list := range was.HooksOf {
			of[folder] = list
		}
		for folder, list := range made {
			of[folder] = withMade(was.HooksOf[folder], list)
		}
		w.set("hooks_of", of)
	}
}

// withMade returns hooks by their moment, with those that run when a working copy is made.
func withMade(all map[string][]jsontext.Value, made []map[string]string) map[string]any {
	with := map[string]any{"made": made}
	for moment, list := range all {
		with[moment] = list
	}
	return with
}

// convertSwitches makes one switch of the two for what the host says, which is on if one of them
// was, and takes out the one that kept waiting work up to date.
func (m *migration) convertSwitches() error {
	err := m.changeWorkspaces(func(w *record, was earlierWorkspace) {
		if was.Revise {
			w.set("repair", true)
		}
		w.drop("revise", "autosync")
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// inboxForm is the form since which it is said for each source what is done with its issues or
// errors.
const inboxForm = 6

// convertInbox goes on to make a task of each issue and of each error where that was on.
func (m *migration) convertInbox() error {
	err := m.changeWorkspaces(func(w *record, was earlierWorkspace) {
		inbox := map[string]any{}
		if was.IssueLabel != "" {
			takes := "off"
			if was.Issues {
				takes = "create"
			}
			tracker := map[string]string{"takes": takes, "label": was.IssueLabel}
			inbox["github"], inbox["linear"] = tracker, tracker
		}
		if was.ErrorsSince != "" {
			inbox["errors"] = map[string]string{"takes": "create", "since": was.ErrorsSince}
		}
		if len(inbox) > 0 {
			w.set("inbox", inbox)
		}
		w.drop("issues", "issue_label", "errors_since")
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// organizationsForm is the form since which a workspace has one organization, and not a second one
// from the sign-in with which it was made.
const organizationsForm = 7

// convertOrganizations has a workspace belong to the organization at Latere for which its person was
// signed in when they made it. One that belongs to a team already stays with it.
func (m *migration) convertOrganizations() error {
	err := m.changeWorkspaces(func(w *record, was earlierWorkspace) {
		if was.OrgID != "" && was.Organization == "" {
			w.set("organization", "latere:"+was.OrgID)
		}
		w.drop("org_id")
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// pushEach has the workspaces push whose owner has not chosen how work lands.
func (m *migration) pushEach() error {
	err := m.changeWorkspaces(func(w *record, was earlierWorkspace) {
		if cmp.Or(was.Shipping["land"], was.Shipping["release"], was.Shipping["command"]) == "" {
			w.set("shipping", map[string]string{"land": "push", "release": "none", "command": ""})
		}
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
