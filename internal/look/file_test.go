// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package look_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir string) string {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "a change")
	return git(t, dir, "rev-parse", "HEAD")
}

// prints reads the changes to files below db since a commit, by their path.
func prints(t *testing.T, dir, from string) map[string]string {
	t.Helper()
	files, err := look.Read(t.Context(), "/folder", dir, from, "", look.Paths{"db/"})
	if err != nil {
		t.Fatal(err)
	}
	of := map[string]string{}
	for _, f := range files {
		if f.Folder != "/folder" || f.Print == "" {
			t.Errorf("a change is %+v", f)
		}
		of[f.Path] = f.Print
	}
	return of
}

const table = "-- people\ncreate table a (\n  id int\n);\n"

// TestRead has each kind of change, before and after it is committed. The print is the
// same for both, because a person looks at the first and the second lands.
func TestRead(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "db/old.sql", table)
	write(t, repo, "db/gone.sql", "drop table b;\n")
	write(t, repo, "db/moved.sql", table+"-- moved\n")
	from := commit(t, repo)

	write(t, repo, "db/old.sql", strings.Replace(table, "id int", "id text", 1))
	write(t, repo, "db/new.sql", "create table c;\n")
	write(t, repo, "db/picture", "a\x00b")
	write(t, repo, "db/empty", "")
	write(t, repo, "src/a.go", "package a\n")
	git(t, repo, "rm", "-q", "db/gone.sql")
	git(t, repo, "mv", "db/moved.sql", "db/there.sql")
	before := prints(t, repo, from)
	if len(before) != 7 || before["db/gone.sql"] == "" || before["db/moved.sql"] == "" || before["db/there.sql"] == "" || before["db/empty"] == "" {
		t.Fatalf("the changes are %v", before)
	}
	seen := map[string]bool{}
	for path, print := range before {
		if seen[print] {
			t.Errorf("%s has the print of another file", path)
		}
		seen[print] = true
	}
	commit(t, repo)
	for path, print := range prints(t, repo, from) {
		if before[path] != print {
			t.Errorf("%s has another print once it is committed", path)
		}
	}
}

// TestRead_WhatOthersChangeIsNoOtherChange puts the work on commits that change the same
// file elsewhere. Only what the work changes itself makes another print.
func TestRead_WhatOthersChangeIsNoOtherChange(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("-- head\n", 20)
	without := strings.Replace(table, "-- people\n", "", 1)
	repo := testrepo.New(t, "db/a.sql", head+table)
	from := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "checkout", "-q", "-b", "work")
	write(t, repo, "db/a.sql", head+without)
	commit(t, repo)
	before := prints(t, repo, from)["db/a.sql"]

	git(t, repo, "checkout", "-q", "main")
	write(t, repo, "db/a.sql", "-- by others\n"+head+table)
	from = commit(t, repo)
	git(t, repo, "checkout", "-q", "work")
	git(t, repo, "rebase", "-q", "main")
	if got := prints(t, repo, from)["db/a.sql"]; got != before {
		t.Error("the change has another print on another commit")
	}
	// What is taken out begins like the name of a file in a diff: "--- people".
	write(t, repo, "db/a.sql", "-- by others\n"+strings.TrimPrefix(head, "-- head\n")+table)
	if got := prints(t, repo, from)["db/a.sql"]; got == before {
		t.Error("another change has the same print")
	}
}

func TestRead_WithoutPathsOrWithoutTheCommit(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "db/a.sql", table)
	if files, err := look.Read(t.Context(), repo, repo, "nothing", "", nil); err != nil || files != nil {
		t.Errorf("without a path there is %v, %v", files, err)
	}
	if _, err := look.Read(t.Context(), repo, repo, "nothing", "", look.Paths{"db/"}); err == nil {
		t.Error("a commit that is not there was read")
	}
}

func TestMissing(t *testing.T) {
	t.Parallel()
	a, b := look.File{Folder: "/f", Path: "a", Print: "1"}, look.File{Folder: "/f", Path: "b", Print: "1"}
	changed := b
	changed.Print = "2"
	if got := look.Missing([]look.File{a, changed}, []look.File{a, b}); len(got) != 1 || got[0] != changed {
		t.Errorf("to be looked at is %+v", got)
	}
}
