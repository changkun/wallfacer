// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// mutateGroups runs one atomic read-modify-write over workspaces.json under
// persistMu. apply receives the freshly loaded groups and returns the set to
// persist; returning a nil slice with a nil error skips the write. Callers must
// not invoke other persisting manager methods from inside apply (persistMu is
// not reentrant); do post-persist work after mutateGroups returns.
func (m *Manager) mutateGroups(apply func(groups []Workspace) ([]Workspace, error)) error {
	m.persistMu.Lock()
	defer m.persistMu.Unlock()
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		return err
	}
	next, err := apply(groups)
	if err != nil {
		return err
	}
	if next == nil {
		return nil
	}
	return SaveGroups(m.ConfigDir, next)
}

// newWorkspaceID mints a fresh stable workspace identity.
func newWorkspaceID() string { return uuid.NewString() }

// nowStamp returns the current time as an RFC3339 string for bookkeeping fields.
func nowStamp() string { return time.Now().UTC().Format(time.RFC3339) }

// Create mints a brand-new workspace with a RANDOM DataKey, owned by p (if
// signed in). Because the key is independent of the folder set, a new workspace
// pointing at the same folders as an existing one starts with empty history —
// identity-first, the core property of the redesign. The new workspace is
// put at the front of the list, and is not opened. Each of with can set more of the
// record before anybody sees it, or refuse it.
func (m *Manager) Create(name string, folders []string, p *Principal, with ...func(*Workspace) error) (Workspace, error) {
	validated, err := validate(folders)
	if err != nil {
		return Workspace{}, err
	}
	if len(validated) == 0 {
		return Workspace{}, ErrNoFolder
	}
	var ws Workspace
	err = m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		ws, err = m.newWorkspace(name, validated, p, with)
		ws.takeSpecsChoices(validated, groups)
		return append([]Workspace{ws}, groups...), err
	})
	if err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// newWorkspace returns the record of a workspace that p sets up. The caller holds persistMu.
func (m *Manager) newWorkspace(name string, folders []string, p *Principal, with []func(*Workspace) error) (Workspace, error) {
	now := nowStamp()
	ws := Workspace{
		ID:        newWorkspaceID(),
		Name:      name,
		Folders:   folders,
		DataKey:   prompts.NewDataKey(),
		CreatedAt: now,
		UpdatedAt: now,

		Organization: m.fresh,
	}
	if p != nil {
		ws.CreatedBy = p.Sub
		ws.OrgID = p.OrgID
	}
	for _, set := range with {
		if err := set(&ws); err != nil {
			return Workspace{}, err
		}
	}
	return ws, nil
}

// ForFolder returns the workspace that has this folder and no other, and makes
// one, named after the folder, when p can see none. Where there are several, it
// is the one opened last. It is not opened. Requests that come at the same time
// get the same workspace. with is that of Create, for one that is made.
func (m *Manager) ForFolder(path string, p *Principal, with ...func(*Workspace) error) (Workspace, error) {
	validated, err := validate([]string{path})
	if err != nil {
		return Workspace{}, err
	}
	if len(validated) == 0 {
		return Workspace{}, ErrNoFolder
	}
	folder := validated[0]
	var ws Workspace
	err = m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		known := slices.DeleteFunc(slices.Clone(WorkspacesForPrincipal(groups, p)), func(g Workspace) bool {
			return g.ID == "" || g.Dormant || len(g.Folders) != 1
		})
		lastOpenedFirst(known)
		i := slices.IndexFunc(known, func(g Workspace) bool { return g.Folders[0] == folder })
		if i < 0 {
			i = slices.IndexFunc(known, func(g Workspace) bool { return sameFolder(g.Folders[0], folder) })
		}
		if i >= 0 {
			ws = known[i]
			return nil, nil
		}
		ws, err = m.newWorkspace(folderName(folder), validated, p, with)
		ws.takeSpecsChoices(validated, groups)
		return append([]Workspace{ws}, groups...), err
	})
	if err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// Settle says to which organization a workspace belongs of which nobody has said that: old for
// those that are there, and fresh for those that are made from now on. While old is empty, the
// ones that are there stay as they are.
func (m *Manager) Settle(old, fresh string) error {
	settled := false
	if err := m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		m.fresh = fresh
		for i := range groups {
			if groups[i].Organization == "" && old != "" {
				groups[i].Organization, settled = old, true
			}
		}
		if !settled {
			return nil, nil
		}
		return groups, nil
	}); err != nil {
		return fmt.Errorf("write down to which organization the workspaces belong: %w", err)
	}
	if settled {
		m.changed()
	}
	return nil
}

// sameFolder reports whether two paths lead to one folder. They may differ in
// a link on the way, or in upper and lower case where the disk ignores it.
func sameFolder(a, b string) bool {
	inA, errA := os.Stat(a)
	inB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(inA, inB)
}

// folderName is what a folder is called: its last part, or the whole path for
// the root of a drive.
func folderName(path string) string {
	if filepath.Dir(path) == path {
		return path
	}
	return filepath.Base(path)
}

// Update changes the settings of a workspace: edit sets its name, its folders,
// its limits or its choices on the record. The record is stored when it is valid,
// and when edit does not refuse, and stays as it was otherwise. Its identity and its
// history are never touched.
func (m *Manager) Update(id string, edit func(*Workspace) error) (Workspace, error) {
	moved, given := false, false
	ws, err := m.change(id, func(ws *Workspace) error {
		before, of := slices.Clone(ws.Folders), ws.Organization
		if err := edit(ws); err != nil {
			return err
		}
		given = ws.Organization != of
		moved = !slices.Equal(before, ws.Folders)
		if moved {
			if err := ws.goTo(ws.Folders); err != nil {
				return err
			}
			groups, err := LoadGroups(m.ConfigDir)
			if err != nil {
				return err
			}
			added := slices.DeleteFunc(slices.Clone(ws.Folders), func(folder string) bool { return slices.Contains(before, folder) })
			ws.takeSpecsChoices(added, groups)
		}
		err := ws.checkShipping(before)
		if err != nil {
			return err
		}
		if err := ws.checkHooks(before); err != nil {
			return err
		}
		if err := ws.checkSpecs(before); err != nil {
			return err
		}
		if ws.LookAt, err = ws.LookAt.Tidy(); err != nil {
			return err
		}
		return ws.checkPrograms(before)
	})
	if err != nil {
		return Workspace{}, err
	}
	if moved {
		m.mu.Lock()
		if o, ok := m.open[ws.DataKey]; ok {
			o.snapshot.Workspaces = ws.Folders
		}
		m.mu.Unlock()
	}
	if moved || given {
		m.changed()
	}
	return ws, nil
}

// goTo gives the workspace other folders.
func (w *Workspace) goTo(folders []string) error {
	validated, err := validate(folders)
	if err != nil {
		return err
	}
	if len(validated) == 0 {
		return ErrNoFolder
	}
	w.Folders, w.Dormant = validated, false
	return nil
}

// change applies fn to the record of a workspace and returns the record as it is
// now. The record stays as it is when fn returns an error.
func (m *Manager) change(id string, fn func(*Workspace) error) (Workspace, error) {
	var out Workspace
	err := m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		i := findByID(groups, id)
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		if err := fn(&groups[i]); err != nil {
			return nil, err
		}
		groups[i].UpdatedAt = nowStamp()
		out = groups[i]
		return groups, nil
	})
	return out, err
}

// NoteOpened records that somebody went to the workspace now. It moves to the
// front of the list, and is what the console shows at its next start.
func (m *Manager) NoteOpened(id string) error {
	return m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		i := findByID(groups, id)
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		ws := groups[i]
		ws.OpenedAt = nowStamp()
		return append([]Workspace{ws}, slices.Delete(groups, i, i+1)...), nil
	})
}

// Switches are the switches of the automation of a workspace. One that is nil
// has never been set, or is to stay as it is.
type Switches struct {
	Autoimplement *bool
	Autotest      *bool
	Autosubmit    *bool
	Review        *bool
	Repair        *bool
	ErrorsSince   *time.Time // the zero time takes it back
	Issues        *bool
	IssueLabel    *string
	Releases      *shipchoice.Alone
}

// Switches returns the stored switches of the workspace.
func (w Workspace) Switches() Switches {
	return Switches{w.Autoimplement, w.Autotest, w.Autosubmit, w.Review, w.Repair, w.ErrorsSince, w.Issues, w.IssueLabel, w.Releases}
}

// SetSwitches stores the switches that are set in s for a workspace.
func (m *Manager) SetSwitches(id string, s Switches) error {
	_, err := m.change(id, func(ws *Workspace) error {
		ws.Autoimplement = cmp.Or(s.Autoimplement, ws.Autoimplement)
		ws.Autotest = cmp.Or(s.Autotest, ws.Autotest)
		ws.Autosubmit = cmp.Or(s.Autosubmit, ws.Autosubmit)
		ws.Review = cmp.Or(s.Review, ws.Review)
		ws.Repair = cmp.Or(s.Repair, ws.Repair)
		ws.Issues = cmp.Or(s.Issues, ws.Issues)
		ws.IssueLabel = cmp.Or(s.IssueLabel, ws.IssueLabel)
		ws.Releases = cmp.Or(s.Releases, ws.Releases)
		if ws.ErrorsSince = cmp.Or(s.ErrorsSince, ws.ErrorsSince); ws.ErrorsSince != nil && ws.ErrorsSince.IsZero() {
			ws.ErrorsSince = nil
		}
		return nil
	})
	return err
}

// Delete removes a workspace and permanently wipes its data: the tasks, the
// whiteboard, the chats, and the specs in the app of repositories that no other workspace has. One that is open is closed, whoever holds it. It does
// nothing for an unknown id.
func (m *Manager) Delete(id string) error {
	var gone *Workspace
	var left []Workspace
	if err := m.mutateGroups(func(groups []Workspace) ([]Workspace, error) {
		i := findByID(groups, id)
		if i < 0 {
			return nil, nil
		}
		ws := groups[i]
		gone = &ws
		left = slices.Delete(groups, i, i+1)
		return left, nil
	}); err != nil || gone == nil {
		return err
	}
	m.clearTasks(id, gone.DataKey)
	m.wipe(gone.DataKey)
	m.forgetSpecs(gone.Folders, left)
	return nil
}

// clearTasks runs what OnDelete registered. The store of a workspace that is not
// open is opened for it.
func (m *Manager) clearTasks(id, dataKey string) {
	m.hooksMu.Lock()
	fns := slices.Clone(m.onDelete)
	m.hooksMu.Unlock()
	if len(fns) == 0 {
		return
	}
	tasks := m.storeOf(dataKey)
	defer m.Hold(dataKey)() // one of them may be the last to have it open
	if tasks == nil {
		dir := filepath.Join(m.DataDir, dataKey)
		if _, err := os.Stat(dir); err != nil {
			return // it was never opened
		}
		var err error
		if tasks, err = m.OpenStore(dir); err != nil {
			logger.Main.Warn("delete workspace: its tasks cannot be read, so their working copies stay", "dir", dir, "error", err)
			return
		}
		defer tasks.Close()
	}
	for _, fn := range slices.Backward(fns) {
		fn(id, tasks)
	}
}

// storeOf returns the tasks of an open workspace, nil when it is not open. It
// waits for one that is being opened.
func (m *Manager) storeOf(dataKey string) *store.Store {
	m.mu.RLock()
	o, ok := m.open[dataKey]
	m.mu.RUnlock()
	if !ok {
		return nil
	}
	<-o.ready
	return o.snapshot.Store
}

// wipe closes the store of a workspace and removes the folders of its tasks and
// of its chats.
func (m *Manager) wipe(dataKey string) {
	m.storeOf(dataKey) // one that is being opened is closed once it is there
	m.mu.Lock()
	if o, ok := m.open[dataKey]; ok {
		m.close(o)
	}
	m.mu.Unlock()
	m.changed()
	for _, dir := range []string{filepath.Join(m.DataDir, dataKey), store.AgentSessionUsageDir(m.ConfigDir, dataKey)} {
		if err := os.RemoveAll(dir); err != nil {
			logger.Main.Warn("delete workspace: a folder of it stays", "dir", dir, "error", err)
		}
	}
}

// ListWorkspaces returns the workspaces visible to p (nil = local, sees all),
// the one opened last first.
func (m *Manager) ListWorkspaces(p *Principal) ([]Workspace, error) {
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		return nil, err
	}
	visible := WorkspacesForPrincipal(groups, p)
	lastOpenedFirst(visible)
	return visible, nil
}

// WorkspaceByID returns the workspace with the given id, if present.
func (m *Manager) WorkspaceByID(id string) (Workspace, bool, error) {
	groups, err := LoadGroups(m.ConfigDir)
	if err != nil {
		return Workspace{}, false, err
	}
	i := findByID(groups, id)
	if i < 0 {
		return Workspace{}, false, nil
	}
	return groups[i], true, nil
}
