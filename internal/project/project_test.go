// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package project_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/project"
)

// named returns the names of the projects, with a dot behind one that is closed.
func named(t *testing.T, f project.Folder) (names []string) {
	t.Helper()
	all, err := f.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		name := p.Name
		if !p.Closed.IsZero() {
			name += "."
		}
		names = append(names, name)
	}
	return names
}

func create(t *testing.T, f project.Folder, name string) project.Project {
	t.Helper()
	p, err := f.Create(name, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestList checks that a workspace always has a project, and in which order they come.
func TestList(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	f := project.Of(data)
	if got := named(t, f); !slices.Equal(got, []string{"General"}) {
		t.Fatalf("a workspace begins with the projects %q", got)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Error("asking for the projects made a folder")
	}
	reports := create(t, f, " Reports ")
	create(t, f, "login")
	create(t, f, "Billing")
	if _, err := f.Change(reports.ID, project.Change{Closed: new(true)}); err != nil {
		t.Fatal(err)
	}
	if got := named(t, project.Of(data)); !slices.Equal(got, []string{"General", "Billing", "login", "Reports."}) {
		t.Errorf("the projects are %q", got)
	}
	if _, err := f.Change(reports.ID, project.Change{Closed: new(false)}); err != nil {
		t.Fatal(err)
	}
	if got := named(t, f); !slices.Equal(got, []string{"General", "Billing", "login", "Reports"}) {
		t.Errorf("after one is open again, the projects are %q", got)
	}
}

// TestChange checks that a change keeps what it does not name, also in the first project.
func TestChange(t *testing.T) {
	f := project.Of(t.TempDir())
	p, err := f.Create("Reports", "One file for the accountant.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Change(p.ID, project.Change{Name: new("Export")}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Find(p.ID); err != nil || got.Name != "Export" || got.Goal != "One file for the accountant." || !got.Created.Equal(p.Created) {
		t.Errorf("the project is %+v, %v", got, err)
	}
	if _, err := f.Change(project.First, project.Change{Goal: new("Keep it running.")}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Find(project.First); err != nil || got.Name != "General" || got.Goal != "Keep it running." {
		t.Errorf("the first project is %+v, %v", got, err)
	}
	if got := named(t, f); !slices.Equal(got, []string{"General", "Export"}) {
		t.Errorf("the projects are %q", got)
	}
}

// TestRefused checks what a project cannot be, and that it stays as it was.
func TestRefused(t *testing.T) {
	f := project.Of(t.TempDir())
	p := create(t, f, "Reports")
	for what, c := range map[string]struct {
		id     string
		change project.Change
		want   error
	}{
		"no name":                       {p.ID, project.Change{Name: new("  ")}, project.ErrName},
		"a name of two lines":           {p.ID, project.Change{Name: new("a\nb")}, project.ErrName},
		"a long name":                   {p.ID, project.Change{Name: new(strings.Repeat("ü", 81))}, project.ErrName},
		"the name of another":           {p.ID, project.Change{Name: new("general")}, project.ErrTaken},
		"a long goal":                   {p.ID, project.Change{Name: new("Kept"), Goal: new(strings.Repeat("ü", 2001))}, project.ErrGoal},
		"a project that is not there":   {"gone", project.Change{Name: new("Any")}, project.ErrNotFound},
		"the first one, when it closes": {project.First, project.Change{Closed: new(true)}, project.ErrFirst},
	} {
		if _, err := f.Change(c.id, c.change); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", what, err, c.want)
		}
	}
	if _, err := f.Create("REPORTS", ""); !errors.Is(err, project.ErrTaken) {
		t.Errorf("a second project of the same name: %v", err)
	}
	if _, err := f.Change(p.ID, project.Change{Name: new(strings.Repeat("ü", 80))}); err != nil {
		t.Errorf("a name of 80 characters: %v", err)
	}
	if got := named(t, f); !slices.Equal(got, []string{"General", strings.Repeat("ü", 80)}) {
		t.Errorf("the projects are %q", got)
	}
	if _, err := f.Find("gone"); !errors.Is(err, project.ErrNotFound) {
		t.Errorf("a project that is not there: %v", err)
	}
}

// TestUnreadable checks that a file that cannot be read stays as it is.
func TestUnreadable(t *testing.T) {
	data := t.TempDir()
	file := filepath.Join(data, "projects.json")
	if err := os.WriteFile(file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := project.Of(data)
	if _, err := f.List(); err == nil {
		t.Error("a file that cannot be read gives a list")
	}
	if _, err := f.Find(project.First); err == nil {
		t.Error("a file that cannot be read has a first project")
	}
	if _, err := f.Create("Reports", ""); err == nil {
		t.Error("a project was made although the others cannot be read")
	}
	if content, err := os.ReadFile(file); err != nil || string(content) != "{broken" {
		t.Errorf("the file is %q, %v", content, err)
	}
}

// TestNotStored checks that a project that cannot be stored does not exist.
func TestNotStored(t *testing.T) {
	inTheWay := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(inTheWay, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := project.Of(inTheWay).Create("Reports", ""); err == nil {
		t.Error("a project was made in a folder that is a file")
	}
}
