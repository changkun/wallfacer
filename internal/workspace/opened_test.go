// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"path/filepath"
	"slices"
	"testing"
)

func listed(t *testing.T, m *Manager) []string {
	t.Helper()
	all, err := m.ListWorkspaces(nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ws := range all {
		ids = append(ids, ws.ID)
	}
	return ids
}

// The list starts with the workspace that was opened last. Those without a time
// come after the others, in the order of the file.
func TestListWorkspaces_LastOpenedFirst(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	record := func(id, opened string) Workspace {
		return Workspace{ID: id, Folders: []string{t.TempDir()}, DataKey: "key-" + id, OpenedAt: opened}
	}
	gone := record("gone", "")
	gone.Folders = []string{filepath.Join(t.TempDir(), "gone")}
	if err := SaveGroups(configDir, []Workspace{
		record("old-a", ""), record("monday", "2026-12-21T09:00:00Z"), gone, record("tuesday", "2026-12-22T09:00:00Z"),
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := listed(t, m), []string{"tuesday", "monday", "old-a", "gone"}; !slices.Equal(got, want) {
		t.Fatalf("list = %v, want %v", got, want)
	}

	for _, id := range []string{"monday", "old-a"} { // also within one second
		if _, err := m.SwitchByID(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.SwitchByID("gone"); err == nil {
		t.Fatal("a workspace whose folder is gone was opened")
	}
	if got, want := listed(t, m), []string{"old-a", "monday", "tuesday", "gone"}; !slices.Equal(got, want) {
		t.Fatalf("list after opening monday and old-a = %v, want %v", got, want)
	}

	// Changing one is not opening it.
	if _, err := m.Rename("tuesday", "Tuesday"); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, m); got[0] != "old-a" {
		t.Errorf("list after a change of tuesday = %v, want old-a first", got)
	}
}
