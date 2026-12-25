// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// newCountingManager returns a manager with an empty list, the folder of the
// list, and the number of stores that it has opened.
func newCountingManager(t *testing.T) (m *Manager, configDir string, opens *atomic.Int32) {
	t.Helper()
	configDir, opens = t.TempDir(), &atomic.Int32{}
	return NewManager(Config{ConfigDir: configDir, DataDir: t.TempDir(), OpenStore: func(dir string) (*store.Store, error) {
		opens.Add(1)
		return storetest.NewFileStore(t, dir)
	}}), configDir, opens
}

func create(t *testing.T, m *Manager, name string, folders ...string) Workspace {
	t.Helper()
	ws, err := m.Create(name, folders, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func open(t *testing.T, m *Manager, id string) (Snapshot, func()) {
	t.Helper()
	snap, release, err := m.Open(id)
	if err != nil {
		t.Fatal(err)
	}
	return snap, release
}

// openIDs returns the ids of the open workspaces, sorted.
func openIDs(m *Manager) []string {
	var ids []string
	for _, snap := range m.Opened() {
		ids = append(ids, snap.WorkspaceID)
	}
	slices.Sort(ids)
	return ids
}

// Concurrent changes of the list do not lose each other's records.
func TestManager_ConcurrentCreate_NoLostRecords(t *testing.T) {
	m, _, _ := newCountingManager(t)
	const n = 20
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		dir := t.TempDir()
		wg.Go(func() {
			ws, err := m.Create(fmt.Sprintf("ws-%d", i), []string{dir}, nil)
			errs[i] = errors.Join(err, m.NoteOpened(ws.ID))
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if got := listed(t, m); len(got) != n {
		t.Fatalf("%d workspaces after %d were created at once", len(got), n)
	}
}

// Several workspaces are open at once, and each has one store however many open
// it. It closes when the last one lets go, and not before.
func TestOpen_StaysOpenWhileHeld(t *testing.T) {
	m, _, opens := newCountingManager(t)
	a, b := create(t, m, "a", t.TempDir()), create(t, m, "b", t.TempDir())
	if got := m.Opened(); len(got) != 0 {
		t.Fatalf("open before anybody asked: %v", got)
	}

	first, releaseFirst := open(t, m, a.ID)
	second, releaseSecond := open(t, m, a.ID)
	other, releaseOther := open(t, m, b.ID)
	if first.Store != second.Store || first.Store == other.Store {
		t.Fatal("want one store for each workspace")
	}
	if got := opens.Load(); got != 2 {
		t.Errorf("%d stores were opened for 2 workspaces", got)
	}
	if first.WorkspaceID != a.ID || first.Key != a.DataKey || !slices.Equal(first.Workspaces, a.Folders) ||
		first.ScopedDataDir != filepath.Join(m.DataDir, a.DataKey) {
		t.Errorf("open workspace = %+v, want that of %+v", first, a)
	}

	releaseFirst()
	releaseFirst() // twice counts once
	if first.Store.IsClosed() {
		t.Fatal("closed while somebody still has it open")
	}
	kept := m.Hold(a.DataKey)
	releaseSecond()
	if first.Store.IsClosed() || !slices.Contains(openIDs(m), a.ID) {
		t.Fatal("closed while it is held")
	}
	kept()
	if !first.Store.IsClosed() || !slices.Equal(openIDs(m), []string{b.ID}) {
		t.Fatalf("still open after the last one let go: %v", openIDs(m))
	}
	releaseOther()

	again, release := open(t, m, a.ID)
	defer release()
	if again.Store == first.Store || again.Store.IsClosed() {
		t.Error("a workspace that is opened again needs a new store")
	}
	m.Hold("unknown")() // does nothing
}

func TestOpen_AtTheSameTime(t *testing.T) {
	m, _, opens := newCountingManager(t)
	ws := create(t, m, "a", t.TempDir())
	var ready atomic.Bool
	m.OnStoreOpen(func(Snapshot) { ready.Store(true) })
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			_, release, err := m.Open(ws.ID)
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			if !ready.Load() {
				t.Error("the store was seen before the functions of OnStoreOpen ran")
			}
		})
	}
	wg.Wait()
	if got := openIDs(m); len(got) != 0 {
		t.Errorf("open after everybody let go: %v", got)
	}
	if opens.Load() == 0 {
		t.Error("no store was opened")
	}
}

func TestOpen_Refused(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	folder := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	ws := create(t, m, "a", folder)

	if _, _, err := m.Open("unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown workspace: %v, want ErrNotFound", err)
	}
	m.OpenStore = func(string) (*store.Store, error) { return nil, errors.New("disk is broken") }
	if _, _, err := m.Open(ws.ID); err == nil {
		t.Error("opened without its tasks")
	}
	if got := m.Opened(); len(got) != 0 {
		t.Errorf("open after a failure: %v", got)
	}
	m.OpenStore = store.NewFileStore
	_, release := open(t, m, ws.ID) // the failure is not kept
	release()

	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Open(ws.ID); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("workspace whose folder is gone: %v, want fs.ErrNotExist", err)
	}
	if err := os.Remove(workspacesFilePath(configDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(workspacesFilePath(configDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Open(ws.ID); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("list that cannot be read: %v, want its own error", err)
	}
}

// What is left of a list that was lost has no folder, and its history can be
// looked at all the same.
func TestOpen_WithoutFolder(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	if err := SaveGroups(configDir, []Workspace{{ID: "found", DataKey: "0123456789abcdef", Dormant: true}}); err != nil {
		t.Fatal(err)
	}
	snap, release := open(t, m, "found")
	defer release()
	if len(snap.Workspaces) != 0 || snap.Store == nil {
		t.Errorf("open workspace = %+v, want its tasks and no folder", snap)
	}
}

// A record of an early version has no DataKey: its data is under a key made from
// its folders, which must not change with them.
func TestOpen_RecordWithoutDataKey(t *testing.T) {
	m, configDir, _ := newCountingManager(t)
	if err := SaveGroups(configDir, []Workspace{{ID: "old", Folders: []string{t.TempDir()}}}); err != nil {
		t.Fatal(err)
	}
	before, release := open(t, m, "old")
	release()
	if _, err := m.UpdateFolders("old", []string{t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	after, release := open(t, m, "old")
	defer release()
	if before.Key == "" || after.Key != before.Key {
		t.Errorf("key %q became %q with other folders", before.Key, after.Key)
	}
}

func TestSubscribe_ToldOfOpenCloseAndFolders(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws := create(t, m, "a", t.TempDir())
	one, changes := m.Subscribe()
	two, others := m.Subscribe()
	told := func(what string) {
		t.Helper()
		for _, ch := range []<-chan struct{}{changes, others} {
			select {
			case <-ch:
			default:
				t.Errorf("not told of %s", what)
			}
		}
	}
	_, release := open(t, m, ws.ID)
	told("the opening")
	if _, err := m.UpdateFolders(ws.ID, []string{t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	told("the folders")
	release()
	told("the closing")

	m.Unsubscribe(one)
	m.Unsubscribe(one)
	if _, open := <-changes; open {
		t.Error("the channel is open after Unsubscribe")
	}
	m.Unsubscribe(two)
}

func TestFoldersForKey(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws := create(t, m, "a", t.TempDir())
	if got := m.FoldersForKey(ws.DataKey); !slices.Equal(got, ws.Folders) {
		t.Errorf("folders of a workspace that is not open = %v, want %v", got, ws.Folders)
	}
	_, release := open(t, m, ws.ID)
	defer release()
	m.FoldersForKey(ws.DataKey)[0] = "changed"
	if got := m.FoldersForKey(ws.DataKey); !slices.Equal(got, ws.Folders) {
		t.Errorf("folders of an open workspace = %v, want %v", got, ws.Folders)
	}
	if got := m.FoldersForKey("unknown"); got != nil {
		t.Errorf("folders of an unknown workspace = %v", got)
	}
}

// Folders are stored in their clean form, sorted and once each.
func TestCreate_CleansFolders(t *testing.T) {
	m, _, _ := newCountingManager(t)
	a, b := t.TempDir(), t.TempDir()
	want := []string{a, b}
	slices.Sort(want)
	ws := create(t, m, "", b, "  ", a+"/", a+"/.", b, "\t")
	if !slices.Equal(ws.Folders, want) {
		t.Errorf("folders = %v, want %v", ws.Folders, want)
	}

	file := filepath.Join(a, "file.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]error{
		file: ErrNotAFolder, "relative": ErrPathNotAbsolute, filepath.Join(a, "missing"): fs.ErrNotExist, " ": ErrNoFolder,
	} {
		if _, err := m.Create("", []string{path}, nil); !errors.Is(err, want) {
			t.Errorf("Create(%q) = %v, want %v", path, err, want)
		}
		if _, err := m.UpdateFolders(ws.ID, []string{path}); !errors.Is(err, want) {
			t.Errorf("UpdateFolders(%q) = %v, want %v", path, err, want)
		}
	}
}
