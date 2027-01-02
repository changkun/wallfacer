// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func commitAll(t *testing.T, dir string) string {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "a change")
	return testrepo.Tip(t, dir, "HEAD")
}

// lookAt asks for the changes of a task that works in dir.
func lookAt(t *testing.T, dir, from string, paths look.Paths) ([]look.File, error) {
	t.Helper()
	w := computer.New().Work(&store.Task{WorktreePaths: map[string]string{"/folder": dir}})
	return w.LookAt(t.Context(), "/folder", from, paths)
}

// prints reads the changes to files below db since a commit, by their path.
func prints(t *testing.T, dir, from string) map[string]string {
	t.Helper()
	files, err := lookAt(t, dir, from, look.Paths{"db/"})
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

// TestWork_LookAt has each kind of change, before and after it is committed. The print is the
// same for both, because a person looks at the first and the second lands.
func TestWork_LookAt(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "db/old.sql", table)
	write(t, repo, "db/gone.sql", "drop table b;\n")
	write(t, repo, "db/moved.sql", table+"-- moved\n")
	from := commitAll(t, repo)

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
	commitAll(t, repo)
	for path, print := range prints(t, repo, from) {
		if before[path] != print {
			t.Errorf("%s has another print once it is committed", path)
		}
	}
}

// TestWork_LookAt_WhatOthersChangeIsNoOtherChange puts the work on commits that change the same
// file elsewhere. Only what the work changes itself makes another print.
func TestWork_LookAt_WhatOthersChangeIsNoOtherChange(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("-- head\n", 20)
	without := strings.Replace(table, "-- people\n", "", 1)
	repo := testrepo.New(t, "db/a.sql", head+table)
	from := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "checkout", "-q", "-b", "work")
	write(t, repo, "db/a.sql", head+without)
	commitAll(t, repo)
	before := prints(t, repo, from)["db/a.sql"]

	git(t, repo, "checkout", "-q", "main")
	write(t, repo, "db/a.sql", "-- by others\n"+head+table)
	from = commitAll(t, repo)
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

func TestWork_LookAt_WithoutPathsOrWithoutTheCommit(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "db/a.sql", table)
	if files, err := lookAt(t, repo, "nothing", nil); err != nil || files != nil {
		t.Errorf("without a path there is %v, %v", files, err)
	}
	if _, err := lookAt(t, repo, "nothing", look.Paths{"db/"}); err == nil {
		t.Error("a commit that is not there was read")
	}
}

// What a person looks at is the same while the files of the copy are away, and nothing once it is gone.
func TestWork_LookAt_AtAnyTime(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	here, _ := rooms(t)
	for what, folder := range map[string]string{"a repository": testrepo.New(t, "a.txt", "a"), "a folder": t.TempDir()} {
		w, task, dir := workIn(t, here, folder)
		task.Targets = map[string]string{folder: "main"}
		read := func() []look.File {
			t.Helper()
			files, err := w.LookAt(ctx, folder, "", look.Paths{"new.txt", "work.txt"})
			must(t, err)
			return files
		}
		files := read()
		if len(files) != 2 || files[0].Path != "new.txt" || files[1].Path != "work.txt" || files[0].Folder != folder {
			t.Errorf("%s: the changes are %+v", what, files)
		}
		if copied := here.Copy(folder, dir); !copied.Plain() {
			_, err := w.PutAway(ctx)
			must(t, err)
			stands(t, copied, place.Away)
			if away := read(); !slices.Equal(away, files) {
				t.Errorf("without the files of the copy the changes are %+v, want %+v", away, files)
			}
		}
		must(t, here.Copy(folder, dir).Drop(ctx, "task/x"))
		if files := read(); len(files) > 0 {
			t.Errorf("%s: without a copy the changes are %+v", what, files)
		}
	}
}
