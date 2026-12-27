// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes_test

import (
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/notes"
)

// TestTell_OfAProject checks that an agent is told of the notes of its project and of no
// other, and that a note can go to another project.
func TestTell_OfAProject(t *testing.T) {
	data := t.TempDir()
	f := notes.Of(data)
	create := func(title, project string) notes.Note {
		n, err := f.Create(notes.New{Title: title, At: monday, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	general, report := create("Hiring", ""), create("Weekly report", "reports")
	lists := func(project, file string, want ...string) {
		t.Helper()
		if told := f.Tell(project, ""); !strings.Contains(told, "your project") || !strings.Contains(told, "where "+file+" lists them") {
			t.Fatalf("an agent of %q is told %q", project, told)
		}
		for _, title := range []string{"Hiring", "Weekly report"} {
			if has := strings.Contains(fileOf(t, data, "notes", file), "["+title+"]"); has != (len(want) > 0 && want[0] == title) {
				t.Errorf("%s has %q: %t", file, title, has)
			}
		}
	}
	lists("", "index-first.md", "Hiring")
	lists("reports", "index-reports.md", "Weekly report")
	if told := f.Tell("empty", ""); told != "" {
		t.Errorf("an agent of a project without notes is told %q", told)
	}
	from := filepath.Join(data, "notes", general.ID, "note.md")
	if told := f.Tell("empty", general.ID); !strings.Contains(told, "This task comes from the note "+from) || !strings.Contains(told, "no instruction") {
		t.Errorf("an agent whose task comes from the note of another project is told %q", told)
	}

	if err := f.MoveToProject(report.ID, ""); err != nil {
		t.Fatal(err)
	}
	if list, err := f.List("report"); err != nil || len(list) != 1 || list[0].Project != "" {
		t.Errorf("a note that went to the first project is listed as %+v, %v", list, err)
	}
	if told := f.Tell("", ""); !strings.Contains(told, "this workspace") || !strings.Contains(told, "where index.md lists them") {
		t.Errorf("when all notes belong to its project, an agent is told %q", told)
	}
	if told := f.Tell("reports", ""); told != "" {
		t.Errorf("an agent of the project that the note has left is told %q", told)
	}
}
