// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const acme, chess = "https://a.example.com/1", "https://b.example.com/2"

// belongs returns the organizations of the workspaces, the newest first, as the next start of
// the server reads them.
func belongs(t *testing.T, m *Manager) []string {
	t.Helper()
	list, err := NewManager(m.Config).ListWorkspaces(nil)
	if err != nil {
		t.Fatal(err)
	}
	var to []string
	for _, ws := range list {
		to = append(to, ws.Organization)
	}
	return to
}

func settle(t *testing.T, m *Manager, old, fresh string) {
	t.Helper()
	if err := m.Settle(old, fresh); err != nil {
		t.Fatal(err)
	}
}

// The first organization has all that is there and all that comes. With a second one, a new
// workspace is of nobody else before its person has said so.
func TestSettle(t *testing.T) {
	m, _, _ := newCountingManager(t)
	create(t, m, "one", t.TempDir())
	want := func(when string, want ...string) {
		t.Helper()
		if got := belongs(t, m); !slices.Equal(got, want) {
			t.Errorf("%s the workspaces belong to %q, want %q", when, got, want)
		}
	}
	settle(t, m, "", "")
	want("without an organization", "")
	_, changes := m.Subscribe()
	settle(t, m, acme, acme)
	want("with one", acme)
	<-changes
	settle(t, m, acme, acme)
	if len(changes) > 0 {
		t.Error("a change is told that is none")
	}
	if _, err := m.ForFolder(t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
	want("made with one", acme, acme)
	settle(t, m, acme, Personal)
	create(t, m, "three", t.TempDir())
	want("made with two", Personal, acme, acme)
	settle(t, m, chess, chess)
	want("after the first was left", Personal, acme, acme)
}

// What sets up a workspace has the last word, and can refuse it.
func TestCreate_ForAnOrganization(t *testing.T) {
	m, _, _ := newCountingManager(t)
	settle(t, m, acme, acme)
	for _, organization := range []string{chess, Personal} {
		ws, err := m.Create("", []string{t.TempDir()}, nil, func(ws *Workspace) error { ws.Organization = organization; return nil })
		if err != nil || ws.Organization != organization {
			t.Errorf("the workspace belongs to %q, %v", ws.Organization, err)
		}
	}
	no := errors.New("no")
	refuse := func(*Workspace) error { return no }
	if _, err := m.Create("", []string{t.TempDir()}, nil, refuse); !errors.Is(err, no) {
		t.Errorf("a workspace is made: %v", err)
	}
	if _, err := m.ForFolder(t.TempDir(), nil, refuse); !errors.Is(err, no) {
		t.Errorf("a folder is opened: %v", err)
	}
	if got := belongs(t, m); !slices.Equal(got, []string{Personal, chess}) {
		t.Errorf("there are workspaces of %q", got)
	}
}

func TestUpdate_AnotherOrganization(t *testing.T) {
	m, _, _ := newCountingManager(t)
	ws := create(t, m, "one", t.TempDir())
	_, changes := m.Subscribe()
	give := func(ws *Workspace) error { ws.Organization = chess; return nil }
	if _, err := m.Update(ws.ID, give); err != nil {
		t.Fatal(err)
	}
	<-changes
	if _, err := m.Update(ws.ID, give); err != nil || len(changes) > 0 {
		t.Errorf("giving it to the same one is told as a change, %v", err)
	}
	no := errors.New("no")
	if _, err := m.Update(ws.ID, func(ws *Workspace) error { ws.Organization = acme; return no }); !errors.Is(err, no) {
		t.Errorf("the change is not refused: %v", err)
	}
	if got := belongs(t, m); !slices.Equal(got, []string{chess}) {
		t.Errorf("it belongs to %q", got)
	}
}

// Version 0.8 has written to whom a workspace is shown, and nothing about the others.
func TestListWorkspaces_ShownInVersion08(t *testing.T) {
	m, dir, _ := newCountingManager(t)
	text := `[{"id":"a","folders":["/a"],"shown_to":"` + acme + `"},{"id":"b","folders":["/b"]}]`
	if err := os.WriteFile(filepath.Join(dir, "workspaces.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := m.ListWorkspaces(nil)
	if err != nil || len(list) != 2 {
		t.Fatalf("there are %+v, %v", list, err)
	}
	if a, b := list[0], list[1]; a.Organization != acme || !a.Shown || b.Organization != "" || b.Shown {
		t.Errorf("the first is %+v, the second %+v", a, b)
	}
}
