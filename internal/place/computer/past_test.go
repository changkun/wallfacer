// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestRepository_WhereACommitHasGotTo(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo, first := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "switch", "-q", "-c", "side")
	if got := repo.Main(ctx); got != "side" {
		t.Errorf("without a remote the main branch is %q, want the one that is checked out", got)
	}
	git(t, folder, "switch", "-q", "main")
	testrepo.Publish(t, folder)
	git(t, folder, "switch", "-q", "side")
	if got := repo.Main(ctx); got != "main" {
		t.Errorf("the main branch of the remote is %q", got)
	}
	aside := commit(t, folder, "side.txt", "side\n")
	git(t, folder, "switch", "-q", "main")
	here := commit(t, folder, "here.txt", "here\n")

	if tips, err := repo.Tips(ctx, "main"); err != nil || tips != (place.Tips{Here: here, Remote: first}) {
		t.Errorf("main is at %+v (%v)", tips, err)
	}
	if tips, err := repo.Tips(ctx, "side"); err != nil || tips != (place.Tips{Here: aside}) {
		t.Errorf("the branch that was not pushed is at %+v (%v)", tips, err)
	}
	for _, c := range []struct {
		what string
		got  bool
		want bool
	}{
		{"an earlier commit is in the history of a later one", repo.IsIn(ctx, first, here), true},
		{"a commit is in its own history", repo.IsIn(ctx, here, here), true},
		{"a later one is in that of an earlier one", repo.IsIn(ctx, here, first), false},
		{"one of another branch is in it", repo.IsIn(ctx, aside, here), false},
		{"one that is not here is in it", repo.IsIn(ctx, strings.Repeat("a", 40), here), false},
		{"the branch has its commit", repo.IsOn(ctx, here, "main"), true},
		{"another branch has it", repo.IsOn(ctx, here, "side"), false},
		{"a branch that is not there has it", repo.IsOn(ctx, here, "gone"), false},
		{"the remote has what was pushed", repo.IsSent(ctx, first, "main"), true},
		{"the remote has what was not pushed", repo.IsSent(ctx, here, "main"), false},
		{"the remote has a branch that was not pushed", repo.IsSent(ctx, first, "side"), false},
	} {
		if c.got != c.want {
			t.Errorf("%s: %t", c.what, c.got)
		}
	}
	if all, err := repo.Hashes(ctx); err != nil || !slices.Equal(all, []string{here, first}) {
		t.Errorf("the history is %q (%v)", all, err)
	}
}

func TestRepository_FilesOfACommit(t *testing.T) {
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	for name, text := range map[string]string{
		"jobs/one.yml": "\none: 1\n\n", "jobs/two.yaml": "two", "jobs/empty.yml": "", "jobs/vier über.yml": "4", "jobs/read.me": "no", "jobs/old.yml/in.yml": "below", "übrig.txt": "x",
	} {
		write(t, folder, name, text)
	}
	git(t, folder, "add", ".")
	git(t, folder, "commit", "-q", "-m", "jobs")
	commit := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "rm", "-q", "-r", "jobs")

	files, err := repo.FilesAt(t.Context(), commit)
	if want := []string{"a.txt", "jobs/empty.yml", "jobs/old.yml/in.yml", "jobs/one.yml", "jobs/read.me", "jobs/two.yaml", "jobs/vier über.yml", "übrig.txt"}; err != nil || !slices.Equal(slices.Sorted(slices.Values(files)), want) {
		t.Errorf("the commit has %q (%v), want %q", files, err, want)
	}
	must(t, os.MkdirAll(filepath.Join(folder, "below"), 0o755))
	want := map[string]string{"jobs/one.yml": "\none: 1\n\n", "jobs/two.yaml": "two", "jobs/empty.yml": "", "jobs/vier über.yml": "4"}
	if texts, err := computer.New().Repository(filepath.Join(folder, "below")).TextsIn(t.Context(), commit, "jobs", ".yml", ".yaml"); err != nil || !maps.Equal(texts, want) {
		t.Errorf("from a folder below the texts are %q (%v), want %q", texts, err, want)
	}
	starts := testrepo.Starts(t, func(t *testing.T) {
		texts, err := repo.TextsIn(t.Context(), commit, "jobs", ".yml", ".yaml")
		if err != nil || !maps.Equal(texts, want) {
			t.Errorf("the texts are %q (%v), want %q", texts, err, want)
		}
	})
	if !slices.Equal(starts, []string{"ls-tree", "cat-file"}) {
		t.Errorf("git is started for %q", starts)
	}
	if texts, err := repo.TextsIn(t.Context(), commit, "none", ".yml"); len(texts) != 0 || err != nil {
		t.Errorf("a folder that is not there has %q (%v)", texts, err)
	}
}

func TestRepository_Writers(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "one\ntwo\n")
	repo, first := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")
	second := commit(t, folder, "a.txt", "zero\none\ntwo\n")
	write(t, folder, "a.txt", "zero\none\ntwo\nthree\n")
	for _, c := range []struct {
		what     string
		from, to int
		at       string
		want     []string
	}{
		{"a line", 1, 1, "", []string{second}},
		{"two lines", 1, 2, "", []string{second, first}},
		{"a line as it was", 1, 1, first, []string{first}},
		{"a line that is not committed", 3, 4, "", nil},
	} {
		if got, err := repo.Writers(t.Context(), "a.txt", c.from, c.to, c.at); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s is by %q (%v), want %q", c.what, got, err, c.want)
		}
	}
	if got, err := repo.Writers(t.Context(), "a.txt", 7, 8, ""); err == nil {
		t.Errorf("lines that are not there are by %q", got)
	}
}

func TestRepository_Touched(t *testing.T) {
	t.Parallel()
	top := testrepo.New(t, "top.txt", "top\n")
	folder := filepath.Join(top, "app")
	write(t, top, "app/kept.txt", "1\n")
	write(t, top, "app/gone.txt", "1\n")
	write(t, top, "app/edited.txt", "1\n")
	git(t, top, "add", ".")
	git(t, top, "commit", "-q", "-m", "app: begin\n\nWith three files.")
	begin := testrepo.Tip(t, top, "HEAD")
	git(t, top, "rm", "-q", "app/gone.txt")
	write(t, top, "app/sub/neu é.txt", "1\n")
	write(t, top, "app/kept.txt", "2\n")
	git(t, top, "add", ".")
	git(t, top, "commit", "-q", "-m", "app: go on")
	goOn := testrepo.Tip(t, top, "HEAD")
	write(t, top, "app/edited.txt", "2\n")

	repo := computer.New().Repository(folder)
	all, err := repo.Touched(t.Context(), 2)
	must(t, err)
	if len(all) != 2 {
		t.Fatalf("there are %d commits: %+v", len(all), all)
	}
	if c := all[0]; c.Hash != goOn || !slices.Equal(c.Files, []string{"kept.txt", "sub/neu é.txt"}) || c.At.IsZero() {
		t.Errorf("the newest commit is %+v", c)
	}
	if c := all[1]; c.Hash != begin || !slices.Equal(c.Files, []string{"kept.txt"}) || strings.TrimSpace(c.Message) != "app: begin\n\nWith three files." {
		t.Errorf("the one before it is %+v", c)
	}
	if newest, err := repo.Touched(t.Context(), 1); err != nil || len(newest) != 1 {
		t.Errorf("%d commits are returned (%v), want one", len(newest), err)
	}
}

func TestRepository_Patch(t *testing.T) {
	t.Parallel()
	top := testrepo.New(t, "top.txt", "top\n")
	first := testrepo.Tip(t, top, "HEAD")
	must(t, os.Mkdir(filepath.Join(top, "app"), 0o755))
	repo := computer.New().Repository(filepath.Join(top, "app"))
	second := commit(t, top, "other.txt", "other\n")
	for _, c := range []struct{ from, to, has, hasNot string }{
		{first, second, "+other", "+top"},
		{"", second, "+top", "-top"},
		{"", first, "+top", "+other"},
	} {
		patch, cut, err := repo.Patch(t.Context(), c.from, c.to)
		if err != nil || cut || !strings.Contains(patch, c.has) || strings.Contains(patch, c.hasNot) {
			t.Errorf("from %q to %s: cut %t (%v)\n%s", c.from, c.to, cut, err, patch)
		}
	}
	if _, _, err := repo.Patch(t.Context(), first, strings.Repeat("a", 40)); err == nil || !strings.Contains(err.Error(), "aaa changes") {
		t.Errorf("a commit that is not there: %v", err)
	}
	commit(t, top, "long.txt", strings.Repeat("a long line\n", 200_000))
	if patch, cut, err := repo.Patch(t.Context(), second, "HEAD"); err != nil || !cut || patch == "" {
		t.Errorf("a long change is cut: %t (%v)", cut, err)
	}
}
