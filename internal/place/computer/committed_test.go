// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// An agent that has no tools says what it wants to see, and a stranger can have told it to. So it gets
// what is in the commit, and nothing that is beside it.
func TestCommitted_HasNothingElseOfTheComputer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	around := t.TempDir()
	write(t, around, "secret.txt", "sesame\n")
	folder := filepath.Join(around, "app")
	write(t, folder, "a.txt", "a\n")
	testrepo.Init(t, folder)
	git(t, folder, "add", "-A")
	for name, to := range map[string]string{"file": filepath.Join(around, "secret.txt"), "beside": "../secret.txt", "folder": ".."} {
		write(t, around, "to", to) // as git has a link on every system
		git(t, folder, "update-index", "--add", "--cacheinfo", "120000,"+git(t, folder, "hash-object", "-w", filepath.Join(around, "to"))+","+name)
	}
	git(t, folder, "commit", "-q", "-m", "links")
	write(t, folder, "later.txt", "sesame\n")
	repo, head := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")

	// A link is where it leads to, and nothing of what is there.
	if link, err := repo.Entry(ctx, head, "beside"); err != nil || link.IsFolder || string(link.Text) != "../secret.txt" {
		t.Errorf("the link is %+v (%v)", link, err)
	}
	for _, path := range []string{
		"folder/secret.txt", "../secret.txt", "a.txt/../../secret.txt", filepath.ToSlash(filepath.Join(around, "secret.txt")), ".git/config", "later.txt",
	} {
		if has, err := repo.Entry(ctx, head, path); !errors.Is(err, fs.ErrNotExist) || has.Text != nil || has.Names != nil {
			t.Errorf("at %q there is %+v (%v)", path, has, err)
		}
	}
	if found, err := repo.Find(ctx, head, "sesame"); err != nil || len(found) != 0 {
		t.Errorf("there are %q (%v)", found, err)
	}
	if all, err := repo.All(ctx, head); err != nil || !slices.Equal(all, []string{"a.txt", "beside", "file", "folder"}) {
		t.Errorf("the files are %q (%v)", all, err)
	}
}

func TestCommitted(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "one.\none!\n")
	write(t, folder, "sub/größe.txt", "one. \xff\n")
	write(t, folder, "sub/more/c.txt", "c\n")
	write(t, folder, "bin", "one.\x00")
	git(t, folder, "add", "-A")
	git(t, folder, "update-index", "--add", "--cacheinfo", "160000,"+testrepo.Tip(t, folder, "HEAD")+",inside")
	git(t, folder, "commit", "-q", "-m", "files")
	repo, first := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")

	top, err := repo.Entry(ctx, first, ".")
	if err != nil || !top.IsFolder || !slices.Equal(top.Names, []string{"a.txt", "bin", "inside", "sub"}) {
		t.Errorf("at the top there is %+v (%v)", top, err)
	}
	if sub, err := repo.Entry(ctx, first, "sub"); err != nil || !sub.IsFolder || !slices.Equal(sub.Names, []string{"größe.txt", "more"}) {
		t.Errorf("below there is %+v (%v)", sub, err)
	}
	if bin, err := repo.Entry(ctx, first, "bin"); err != nil || string(bin.Text) != "one.\x00" {
		t.Errorf("the file is %+v (%v)", bin, err)
	}
	for _, path := range []string{"inside", "gone"} {
		if _, err := repo.Entry(ctx, first, path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s has %v", path, err)
		}
	}
	// A folder below the top has the same, so that whoever reads finds a file by the path that they were shown.
	for _, repo := range []place.Committed{repo, computer.New().Repository(filepath.Join(folder, "sub"))} {
		if all, err := repo.All(ctx, first); err != nil || !slices.Equal(all, []string{"a.txt", "bin", "inside", "sub/größe.txt", "sub/more/c.txt"}) {
			t.Errorf("the files are %q (%v)", all, err)
		}
		if found, err := repo.Find(ctx, first, "one"); err != nil || !slices.Equal(found, []string{"a.txt:1:one.", "a.txt:2:one!", "sub/größe.txt:1:one. \uFFFD"}) {
			t.Errorf("the lines are %q (%v)", found, err)
		}
		if more, err := repo.Entry(ctx, first, "sub/more"); err != nil || !slices.Equal(more.Names, []string{"c.txt"}) {
			t.Errorf("below there is %+v (%v)", more, err)
		}
		if c, err := repo.Entry(ctx, first, "sub/more/c.txt"); err != nil || string(c.Text) != "c\n" {
			t.Errorf("the file is %+v (%v)", c, err)
		}
	}

	// Words are no pattern, no option, and not found in what is no text.
	found, err := repo.Find(ctx, first, "one.")
	if err != nil || !slices.Equal(found, []string{"a.txt:1:one.", "sub/größe.txt:1:one. \uFFFD"}) {
		t.Errorf("the lines are %q (%v)", found, err)
	}
	if found, err := repo.Find(ctx, first, "--all"); err != nil || len(found) != 0 {
		t.Errorf("the lines are %q (%v)", found, err)
	}

	gone := strings.Repeat("0", 40)
	if _, err := repo.All(ctx, gone); err == nil {
		t.Error("a commit that is not here has files")
	}
	if _, err := repo.Find(ctx, gone, "one"); err == nil {
		t.Error("a commit that is not here has lines")
	}
}

func TestCommitted_ForkAndDiff(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n")
	start := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "checkout", "-q", "-b", "work")
	long := strings.Repeat("a line of text that is as long as some others\n", 60_000) // more than Compare has
	must(t, os.Mkdir(filepath.Join(folder, "sub"), 0o755))
	commit(t, folder, "sub/long.txt", long+"\xff\n")
	commit(t, folder, "b.txt", "b\n")
	work := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "checkout", "-q", "main")
	commit(t, folder, "a.txt", "later\n")

	// The folder is below the top, and the difference is that of the whole repository.
	git(t, folder, "checkout", "-q", "work")
	repo := computer.New().Repository(filepath.Join(folder, "sub"))
	if fork, err := repo.Fork(ctx, "main", work); err != nil || fork != start {
		t.Errorf("the two part at %q (%v), want %s", fork, err, start)
	}
	diff, err := repo.Diff(ctx, start, work)
	if err != nil || strings.Count(diff, "\n+a line of text") != 60_000 || !strings.Contains(diff, "+\uFFFD\n") ||
		!strings.Contains(diff, "+++ b/sub/long.txt\n") || !strings.Contains(diff, "+++ b/b.txt\n") || strings.Contains(diff, "later") {
		t.Errorf("the difference has %d bytes (%v)", len(diff), err)
	}

	git(t, folder, "checkout", "-q", "--orphan", "other")
	git(t, folder, "commit", "-q", "--allow-empty", "-m", "another beginning")
	if fork, err := computer.New().Repository(folder).Fork(ctx, "main", "other"); err == nil {
		t.Errorf("two histories that have nothing in common part at %q", fork)
	}
	if _, err := computer.New().Repository(folder).Diff(ctx, start, strings.Repeat("0", 40)); err == nil {
		t.Error("a commit that is not here is different")
	}
}
