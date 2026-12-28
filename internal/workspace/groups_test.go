// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testdisk"
)

// TestNormalizeGroups_RemovesGroupsWithNoValidWorkspaces verifies that groups
// containing only empty/whitespace paths are dropped entirely.
func TestNormalizeGroups_RemovesGroupsWithNoValidWorkspaces(t *testing.T) {
	input := []Workspace{
		{Folders: []string{"", "   "}},
	}
	result := NormalizeGroups(input)
	if len(result) != 0 {
		t.Fatalf("expected 0 groups after all-empty workspaces, got %d", len(result))
	}
}

// Without its key a workspace would have the data of all of them, and without an ID it
// cannot be asked for.
func TestLoadGroups_OneThatDoesNotSayWhereItsDataIs(t *testing.T) {
	for _, w := range []Workspace{{ID: "a", Name: "Shop", Folders: []string{"/a"}}, {DataKey: "k", Name: "Shop", Folders: []string{"/a"}}} {
		dir := t.TempDir()
		if err := SaveGroups(dir, []Workspace{{ID: "b", DataKey: "kb", Folders: []string{"/b"}}, w}); err != nil {
			t.Fatal(err)
		}
		if all, err := LoadGroups(dir); err == nil || !strings.Contains(err.Error(), "Shop") {
			t.Errorf("%+v is read as %+v, %v", w, all, err)
		}
	}
}

// Two workspaces can have the same folders. One that is in the file twice is one.
func TestLoadGroups_HasEachWorkspaceOnce(t *testing.T) {
	dir, folders := t.TempDir(), []string{t.TempDir()}
	if err := SaveGroups(dir, []Workspace{{ID: "a", DataKey: "ka", Folders: folders}, {ID: "b", DataKey: "kb", Folders: folders}, {ID: "a", DataKey: "ka", Folders: folders}}); err != nil {
		t.Fatal(err)
	}
	if all, err := LoadGroups(dir); err != nil || len(all) != 2 {
		t.Errorf("workspaces = %+v, %v, want a and b", all, err)
	}
}

// TestLoadGroups_MissingDirectory_ReturnsNilNil verifies graceful handling when
// the entire config directory does not exist.
func TestLoadGroups_MissingDirectory_ReturnsNilNil(t *testing.T) {
	configDir := t.TempDir() + "/nonexistent"
	groups, err := LoadGroups(configDir)
	if err != nil {
		t.Fatalf("LoadGroups on missing dir: %v", err)
	}
	if groups != nil {
		t.Fatalf("LoadGroups on missing dir: expected nil, got %v", groups)
	}
}

// The server reads the workspaces in the background while a person changes them.
// Windows refuses to replace a file that is open.
func TestSaveGroups_WhileTheyAreRead(t *testing.T) {
	dir := t.TempDir()
	groups := []Workspace{{ID: "a", DataKey: "ka", Folders: []string{t.TempDir()}}}
	if err := SaveGroups(dir, groups); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var readers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if got, err := LoadGroups(dir); err != nil || len(got) != 1 {
					t.Errorf("read %v, %v; want the one workspace", got, err)
					return
				}
			}
		})
	}
	for range 100 {
		if err := SaveGroups(dir, groups); err != nil {
			t.Errorf("save: %v", err)
			break
		}
	}
	close(done)
	readers.Wait()
}

// TestSaveGroups_RoundTrip_WithLimits verifies that per-group parallel
// limit overrides survive a save/load cycle, that negative values are
// sanitized to nil (inherit default), and that zero is preserved as a
// deliberate "unlimited" override.
func TestSaveGroups_RoundTrip_WithLimits(t *testing.T) {
	configDir := t.TempDir()
	wsA := t.TempDir()
	wsB := t.TempDir()
	wsC := t.TempDir()

	mp, mtp := 3, 2
	zero := 0
	neg := -1
	input := []Workspace{
		{ID: "a", DataKey: "ka", Name: "Limited", Folders: []string{wsA}, MaxParallel: &mp, MaxTestParallel: &mtp, MaxTurnsAlone: &mtp},
		{ID: "b", DataKey: "kb", Name: "Unlimited", Folders: []string{wsB}, MaxParallel: &zero, MaxTurnsAlone: &zero},
		{ID: "c", DataKey: "kc", Name: "NegativeSanitized", Folders: []string{wsC}, MaxParallel: &neg, MaxTurnsAlone: &neg},
	}
	if err := SaveGroups(configDir, input); err != nil {
		t.Fatalf("SaveGroups: %v", err)
	}
	got, err := LoadGroups(configDir)
	if err != nil {
		t.Fatalf("LoadGroups: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("round-trip: expected 3 groups, got %d", len(got))
	}

	byName := map[string]Workspace{}
	for _, g := range got {
		byName[g.Name] = g
	}
	limited := byName["Limited"]
	if limited.MaxParallel == nil || *limited.MaxParallel != 3 {
		t.Errorf("Limited.MaxParallel: want 3, got %v", limited.MaxParallel)
	}
	if limited.MaxTestParallel == nil || *limited.MaxTestParallel != 2 {
		t.Errorf("Limited.MaxTestParallel: want 2, got %v", limited.MaxTestParallel)
	}
	for name, want := range map[string]int{"Limited": 2, "Unlimited": 0, "NegativeSanitized": 5} {
		if got := byName[name].TurnsAlone(); got != want {
			t.Errorf("%s: %d turns without a person, want %d", name, got, want)
		}
	}

	unlimited := byName["Unlimited"]
	if unlimited.MaxParallel == nil || *unlimited.MaxParallel != 0 {
		t.Errorf("Unlimited.MaxParallel: want 0, got %v", unlimited.MaxParallel)
	}

	sanitized := byName["NegativeSanitized"]
	if sanitized.MaxParallel != nil {
		t.Errorf("NegativeSanitized.MaxParallel: want nil after sanitize, got %v", *sanitized.MaxParallel)
	}
}

// TestLoadGroups_InvalidJSON verifies that malformed JSON returns an error.
func TestLoadGroups_InvalidJSON(t *testing.T) {
	configDir := t.TempDir()
	if err := os.WriteFile(workspacesFilePath(configDir), []byte("not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := LoadGroups(configDir)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// A loss of power does not take the list of the workspaces, without which none opens.
func TestSaveGroups_IsOnTheDisk(t *testing.T) {
	dir := t.TempDir()
	if err := SaveGroups(dir, []Workspace{{ID: "a", DataKey: "ka", Folders: []string{"/a"}}}); err != nil {
		t.Fatal(err)
	}
	testdisk.WantSynced(t, workspacesFilePath(dir))
}

// TestSaveGroups_MkdirAllError verifies that SaveGroups returns an error
// when the parent directory cannot be created.
func TestSaveGroups_MkdirAllError(t *testing.T) {
	// Use a path where a regular file blocks directory creation.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	// configDir is blocker/sub — MkdirAll will fail because blocker is a file.
	configDir := filepath.Join(blocker, "sub")
	err := SaveGroups(configDir, []Workspace{{Folders: []string{"/a"}}})
	if err == nil {
		t.Fatal("expected error when parent dir cannot be created")
	}
}

// TestNormalizeGroupPaths_DeduplicatesPaths verifies that duplicate paths
// are collapsed to a single entry.
func TestNormalizeGroupPaths_DeduplicatesPaths(t *testing.T) {
	ws := t.TempDir()
	result := normalizeGroupPaths([]string{ws, ws, ws})
	if len(result) != 1 {
		t.Fatalf("expected 1 path after dedup, got %d", len(result))
	}
	if result[0] != ws {
		t.Fatalf("expected %q, got %q", ws, result[0])
	}
}
