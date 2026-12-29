// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// move gives a workspace other folders.
func move(folders ...string) func(*Workspace) error {
	return func(ws *Workspace) error { ws.Folders = folders; return nil }
}

// TestUpdate_OtherFoldersKeepIdentityAndHistory is the keystone test of the
// redesign: editing a workspace's folder set must NOT re-key its storage. The
// store pointer, DataKey, and agent-session history must all survive, while the
// snapshot's folder paths update.
func TestUpdate_OtherFoldersKeepIdentityAndHistory(t *testing.T) {
	m, configDir, opens := newCountingManager(t)
	dirA, dirB := t.TempDir(), t.TempDir()

	ws, err := m.Create("proj", []string{dirA}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	snap1, release := open(t, m, ws.ID)
	defer release()

	// Write agent-session history under the active DataKey — this is the
	// directory that the orphaning bug used to strand on a folder edit.
	if err := store.AppendAgentSessionUsage(configDir, snap1.Key, store.TurnUsageRecord{Turn: 1, InputTokens: 42}); err != nil {
		t.Fatalf("seed agent-session usage: %v", err)
	}

	// The membership edit: add a folder.
	if _, err := m.Update(ws.ID, move(dirA, dirB)); err != nil {
		t.Fatalf("Update: %v", err)
	}
	snap2 := m.Opened()[0]

	if got := opens.Load(); got != 1 {
		t.Errorf("Update must not re-open a store: %d were opened", got)
	}
	if snap2.WorkspaceID != ws.ID {
		t.Errorf("workspace id changed: got %q want %q", snap2.WorkspaceID, ws.ID)
	}
	if snap2.Key != snap1.Key {
		t.Errorf("DataKey changed on folder edit: got %q want %q", snap2.Key, snap1.Key)
	}
	if snap2.Store != snap1.Store {
		t.Error("store pointer changed on folder edit; history would be orphaned")
	}
	if len(snap2.Workspaces) != 2 || snap2.Workspaces[0] != min(dirA, dirB) {
		t.Errorf("folders not updated: got %v", snap2.Workspaces)
	}
	recs, err := store.ReadAgentSessionUsage(configDir, snap2.Key, time.Time{})
	if err != nil {
		t.Fatalf("read agent-session usage after edit: %v", err)
	}
	if len(recs) != 1 || recs[0].InputTokens != 42 {
		t.Fatalf("agent-session history lost after folder edit: got %v", recs)
	}
}

// TestCreate_RandomKeyStartsEmpty verifies acceptance criterion 4: a new
// workspace whose folders coincide with an existing one starts empty, because
// Create assigns a random DataKey rather than seeding from the folder set.
func TestCreate_RandomKeyStartsEmpty(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	dirA := t.TempDir()

	ws1, err := m.Create("first", []string{dirA}, nil)
	if err != nil {
		t.Fatalf("Create ws1: %v", err)
	}
	snap1, release := open(t, m, ws1.ID)
	defer release()
	if err := store.AppendAgentSessionUsage(configDir, snap1.Key, store.TurnUsageRecord{Turn: 1, InputTokens: 7}); err != nil {
		t.Fatalf("seed usage: %v", err)
	}

	ws2, err := m.Create("second", []string{dirA}, nil)
	if err != nil {
		t.Fatalf("Create ws2: %v", err)
	}
	if ws2.DataKey == ws1.DataKey {
		t.Fatal("two workspaces over the same folders must not share a DataKey")
	}
	snap2, release := open(t, m, ws2.ID)
	defer release()
	if snap2.Key == snap1.Key || snap2.Store == snap1.Store {
		t.Fatal("two workspaces over the same folders share their data")
	}
	recs, err := store.ReadAgentSessionUsage(configDir, snap2.Key, time.Time{})
	if err != nil {
		t.Fatalf("read usage ws2: %v", err)
	}
	if len(recs) != 0 {
		t.Fatalf("new workspace inherited history from a same-folder workspace: %v", recs)
	}
}

// Deleting a workspace closes it, whoever holds it, and removes its tasks and
// chats. What OnDelete registered sees the tasks before that, open or not.
func TestDelete_WipesData(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	opened, closed := create(t, m, "opened", t.TempDir()), create(t, m, "closed", t.TempDir())
	var cleared []*store.Store
	m.OnDelete(func(_ string, s *store.Store) {
		if s.IsClosed() {
			t.Error("the tasks were closed before they were cleared away")
		}
		cleared = append(cleared, s)
	})
	for _, ws := range []Workspace{opened, closed} {
		_, release := open(t, m, ws.ID)
		release()
		if err := store.AppendAgentSessionUsage(configDir, ws.DataKey, store.TurnUsageRecord{Turn: 1}); err != nil {
			t.Fatalf("seed usage: %v", err)
		}
	}
	snap, release := open(t, m, opened.ID)
	m.OnDelete(func(id string, _ *store.Store) { // it runs first
		if id == opened.ID {
			release()
		}
	})

	for _, ws := range []Workspace{opened, closed} {
		dirs := []string{filepath.Join(m.DataDir, ws.DataKey), store.AgentSessionUsageDir(configDir, ws.DataKey)}
		for _, dir := range dirs {
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("before the workspace %s is deleted: %v", ws.Name, err)
			}
		}
		if err := m.Delete(ws.ID); err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("a folder of the workspace %s is still there: %v", ws.Name, err)
			}
		}
		if _, _, err := m.Open(ws.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("open the deleted workspace %s: %v, want ErrNotFound", ws.Name, err)
		}
	}
	if len(cleared) != 2 || cleared[0] != snap.Store {
		t.Errorf("OnDelete ran for %d stores, want the two of the workspaces", len(cleared))
	}
	if !snap.Store.IsClosed() || len(m.Opened()) != 0 {
		t.Error("the deleted workspace is still open")
	}
	release() // after the fact
	if got := listed(t, m); len(got) != 0 {
		t.Errorf("list = %v, want none", got)
	}
	if err := m.Delete(opened.ID); err != nil {
		t.Errorf("deleting it again: %v", err)
	}
}

// Switches that are not named keep what they were.
func TestSetSwitches(t *testing.T) {
	m, _, _ := newCountingManager(t)
	a, b := create(t, m, "a", t.TempDir()), create(t, m, "b", t.TempDir())
	on, off := new(true), new(false)
	for _, s := range []Switches{{Autoimplement: on, Autosubmit: on}, {Autosubmit: off, Repair: on}} {
		if err := m.SetSwitches(a.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]Switches{a.ID: {Autoimplement: on, Autosubmit: off, Repair: on}, b.ID: {}} {
		ws, _, err := m.WorkspaceByID(id)
		if err != nil || !reflect.DeepEqual(ws.Switches(), want) {
			t.Errorf("switches of %s = %+v, %v; want %+v", ws.Name, ws.Switches(), err, want)
		}
	}
}

// TestRename updates the display name without disturbing identity.
func TestRename(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws, err := m.Create("old", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	renamed, err := m.Update(ws.ID, func(ws *Workspace) error { ws.Name = "new"; return nil })
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed.Name != "new" || renamed.ID != ws.ID || renamed.DataKey != ws.DataKey {
		t.Fatalf("rename altered identity: %+v", renamed)
	}
}

// TestCreate_StampsOwner verifies a signed-in principal is recorded at creation,
// replacing the lazy ClaimGroup-on-switch path.
func TestCreate_StampsOwner(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws, err := m.Create("p", []string{t.TempDir()}, &Principal{Sub: "alice", OrgID: "org-a"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if ws.CreatedBy != "alice" || ws.OrgID != "org-a" {
		t.Fatalf("owner not stamped at creation: %+v", ws)
	}
}
