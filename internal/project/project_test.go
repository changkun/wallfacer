// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package project_test

import (
	"errors"
	"fmt"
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

// TestTake checks that what others have made of a project replaces only what was read here.
func TestTake(t *testing.T) {
	f := project.Of(t.TempDir())
	reports := create(t, f, "Reports")
	theirs := reports
	theirs.Name = "Statistics"
	if err := f.Take(&reports, theirs); err != nil {
		t.Fatal(err)
	}
	other := project.Project{ID: "other", Name: "Statistics"}
	if err := f.Take(nil, other); err != nil {
		t.Fatalf("one of others with a name that is here: %v", err)
	}
	if got := named(t, f); !slices.Equal(got, []string{"General", "Statistics", "Statistics"}) {
		t.Errorf("the projects are %q", got)
	}
	for what, was := range map[string]*project.Project{"changed since": &reports, "made since": nil} {
		if err := f.Take(was, reports); !errors.Is(err, project.ErrChanged) {
			t.Errorf("a project that was %s: %v", what, err)
		}
	}
	if err := f.Take(&other, project.Project{ID: "gone"}); !errors.Is(err, project.ErrChanged) {
		t.Errorf("a project that is not there any more: %v", err)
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

// TestSpecs checks to which project a spec belongs: to the one that names it or the nearest one
// above it, and to the first one otherwise.
func TestSpecs(t *testing.T) {
	f := project.Of(t.TempDir())
	reports, login := create(t, f, "Reports").ID, create(t, f, "Login").ID
	at := func(path string) project.Spec { return project.Spec{Folder: "/app", Path: path} }
	take := func(id string, paths ...string) {
		t.Helper()
		var specs []project.Spec
		for _, path := range paths {
			specs = append(specs, at(path))
		}
		if err := f.TakeSpecs(id, specs); err != nil {
			t.Fatal(err)
		}
	}
	belongs := func(s project.Spec, want string) {
		t.Helper()
		all, err := f.List()
		if err != nil {
			t.Fatal(err)
		}
		if got, named := project.OfSpec(all, s); got != want || named != (want != project.First || s.Path == "specs/a/b/c.md") {
			t.Errorf("%+v is in %q, named %v, want %q", s, got, named, want)
		}
	}
	belongs(at("specs/a.md"), project.First)
	take(reports, "specs/a.md")
	take(login, "specs/a/b.md")
	take(project.First, "specs/a/b/c.md")
	for path, want := range map[string]string{
		"specs/a.md": reports, "specs/a/x.md": reports, "specs/a/b.md": login, "specs/a/b/y.md": login, "specs/a/b/c.md": project.First, "specs/ab.md": project.First,
	} {
		belongs(at(path), want)
	}
	belongs(project.Spec{Folder: "/other", Path: "specs/a.md"}, project.First)

	take(login, "specs/a/b.md", "specs/a/b.md")
	belongs(at("specs/a/b/c.md"), login) // all below goes along
	take(reports, "specs/a/b.md")
	belongs(at("specs/a/b/y.md"), reports)
	if p, err := f.Find(reports); err != nil || !slices.Equal(p.Specs, []project.Spec{at("specs/a.md")}) {
		t.Errorf("the project names %+v, %v, want one spec that holds the other", p.Specs, err)
	}
	if err := f.TakeSpecs("gone", nil); !errors.Is(err, project.ErrNotFound) {
		t.Errorf("a project that is not there takes specs: %v", err)
	}
}

// TestTell checks what an agent is told: the goal and the specs of its project, and nothing
// where nobody has said anything.
func TestTell(t *testing.T) {
	f := project.Of(t.TempDir())
	if told := f.Tell(project.First) + f.Tell("gone"); told != "" {
		t.Errorf("without a goal an agent is told %q", told)
	}
	reports, err := f.Create("Reports", "One file for the accountant.")
	if err != nil {
		t.Fatal(err)
	}
	if want := "This is part of the project \"Reports\". What should come out of the project as a whole:\n\nOne file for the accountant."; f.Tell(reports.ID) != want {
		t.Errorf("an agent is told %q, want %q", f.Tell(reports.ID), want)
	}
	var specs []project.Spec
	for i := range 42 {
		specs = append(specs, project.Spec{Folder: "/app", Path: fmt.Sprintf("specs/%02d.md", i)})
	}
	if err := f.TakeSpecs(reports.ID, specs); err != nil {
		t.Fatal(err)
	}
	const list = ", each with those below it"
	if told := f.Tell(reports.ID); !strings.Contains(told, "The specs of this project"+list+":\n\n- `specs/00.md`\n") || !strings.HasSuffix(told, "- `specs/39.md`\n- and 2 more") {
		t.Errorf("an agent is told %q", told)
	}
	if told := f.Tell(project.First); !strings.HasPrefix(told, "This is part of the project \"General\". These specs"+list+", belong to other projects:\n\n- `specs/00.md`") {
		t.Errorf("an agent of the first project is told %q", told)
	}
	if name := f.Name(reports.ID) + " " + f.Name("gone"); name != "Reports gone" {
		t.Errorf("the names are %q", name)
	}
}
