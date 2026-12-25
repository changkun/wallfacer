// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
)

func TestForFolder(t *testing.T) {
	m, _, _ := newCountingManager(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	app, lib := filepath.Join(home, "app"), filepath.Join(home, "lib")
	file := filepath.Join(home, "notes.txt")
	for _, dir := range []string{app, lib} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Create("both", []string{app, lib}, nil); err != nil {
		t.Fatal(err)
	}
	find := func(path string, p *Principal) Workspace {
		t.Helper()
		ws, err := m.ForFolder(path, p)
		if err != nil {
			t.Fatalf("ForFolder(%q): %v", path, err)
		}
		return ws
	}

	first := find(app, nil)
	if first.Name != "app" || !slices.Equal(first.Folders, []string{app}) {
		t.Fatalf("workspace = %+v, want one named app with this folder alone", first)
	}
	same := []string{app, app + string(filepath.Separator), "~/app", " ~/lib/../app "}
	if runtime.GOOS != "windows" { // making a link needs a privilege there
		link := filepath.Join(home, "link")
		if err := os.Symlink(app, link); err != nil {
			t.Fatal(err)
		}
		same = append(same, link)
	}
	for _, path := range same {
		if got := find(path, nil); got.ID != first.ID {
			t.Errorf("ForFolder(%q) = %+v, want the workspace of the first time", path, got)
		}
	}

	// Of several with the folder it is the one opened last.
	second, err := m.Create("second", []string{app}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.SwitchByID(first.ID); err != nil {
		t.Fatal(err)
	}
	if got := find(app, nil); got.ID != first.ID {
		t.Errorf("ForFolder = %s, want the one that was opened, not %s", got.ID, second.ID)
	}

	// Someone else's workspace is not opened.
	alice, bob := &Principal{Sub: "alice", OrgID: "acme"}, &Principal{Sub: "bob", OrgID: "globex"}
	hers := find(lib, alice)
	if hers.CreatedBy != "alice" || hers.OrgID != "acme" {
		t.Errorf("owner = %q of %q, want alice of acme", hers.CreatedBy, hers.OrgID)
	}
	if his := find(lib, bob); his.ID == hers.ID {
		t.Error("bob got the workspace of alice")
	}

	for path, want := range map[string]error{
		filepath.Join(home, "missing"): fs.ErrNotExist,
		"~/missing":                    fs.ErrNotExist,
		file:                           ErrNotAFolder,
		"app":                          ErrPathNotAbsolute,
		" ":                            ErrNoFolder,
	} {
		if _, err := m.ForFolder(path, nil); !errors.Is(err, want) {
			t.Errorf("ForFolder(%q) fails with %v, want %v", path, err, want)
		}
	}
}

func TestForFolder_AtTheSameTime(t *testing.T) {
	m, _, _ := newCountingManager(t)
	folder := t.TempDir()
	ids := make([]string, 20)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			ws, err := m.ForFolder(folder, nil)
			if err != nil {
				t.Error(err)
			}
			ids[i] = ws.ID
		})
	}
	wg.Wait()
	if all := slices.Compact(ids); len(all) != 1 {
		t.Errorf("one folder became the workspaces %v", all)
	}
	if got := listed(t, m); len(got) != 1 {
		t.Errorf("list = %v, want one workspace", got)
	}
}
