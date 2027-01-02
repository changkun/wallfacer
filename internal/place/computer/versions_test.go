// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(name))
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	must(t, os.WriteFile(file, []byte(text), 0o600))
}

// A folder below the top of its repository names its files as one at the top does.
func TestVersions(t *testing.T) {
	t.Parallel()
	for _, below := range []string{"", "sub"} {
		t.Run("in "+below, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			top := testrepo.New(t, "above.txt", "above\n")
			folder := filepath.Join(top, below)
			repo := computer.New().Repository(folder)
			write(t, folder, "a.txt", "one\n")
			write(t, folder, "texts/ä b.MD", "text\n")
			save := func(message string, files ...string) string {
				t.Helper()
				_, err := repo.Save(ctx, place.Saving{Message: message, Files: files})
				must(t, err)
				return testrepo.Tip(t, folder, "HEAD")
			}
			first := save("first", "a.txt", "texts")
			write(t, folder, "a.txt", "two\n")
			write(t, folder, "new.txt", "new\n")
			second := save("second (1+1).\n\nRound: 1", "a.txt", "new.txt")

			if begins, err := repo.First(ctx); err != nil || begins != git(t, top, "rev-parse", "HEAD~2") {
				t.Errorf("the history begins with %q (%v)", begins, err)
			}
			for commit, want := range map[string]string{first: "one\n", second + "^": "one\n", "HEAD": "two\n"} {
				if text, err := repo.Text(ctx, commit, "a.txt"); err != nil || string(text) != want {
					t.Errorf("the text in %s is %q (%v), want %q", commit, text, err, want)
				}
			}
			if _, err := repo.Text(ctx, first, "new.txt"); err == nil {
				t.Error("a commit has the text of a file that came later")
			}
			if added, err := repo.Added(ctx, second, "."); err != nil || !slices.Equal(added, []string{"new.txt"}) {
				t.Errorf("%q were added (%v)", added, err)
			}
			changed, err := repo.Compare(ctx, first, second)
			if err != nil || changed.Cut || !slices.Equal(changed.Files, []string{"a.txt", "new.txt"}) ||
				!strings.Contains(changed.Patch, "-one\n+two\n") || !strings.Contains(changed.Patch, "+new\n") {
				t.Errorf("between the two: %+v (%v)", changed, err)
			}
			if all, err := repo.Compare(ctx, "", second, "a.txt"); err != nil || !slices.Equal(all.Files, []string{"a.txt"}) || !strings.Contains(all.Patch, "+two\n") {
				t.Errorf("from the beginning: %+v (%v)", all, err)
			}

			write(t, folder, "a.txt", "three\n")
			write(t, folder, "texts/other.md", "other\n")
			write(t, folder, "ignored.md", "ignored\n")
			write(t, folder, ".gitignore", "ignored.md\n")
			if texts, err := repo.Files(ctx, ".md"); err != nil || !slices.Equal(texts, []string{"texts/other.md", "texts/ä b.MD"}) {
				t.Errorf("the texts are %q (%v)", texts, err)
			}
			if !repo.Ignores(ctx, "ignored.md") || repo.Ignores(ctx, "a.txt") {
				t.Error("git is not asked what it ignores")
			}
			said := repo.Outline(ctx, "a.txt", "texts/other.md")
			if !strings.Contains(said, "a.txt | 2 +-") || !strings.HasSuffix(said, "New files:\ntexts/other.md") {
				t.Errorf("the outline is %q", said)
			}
		})
	}
}

func TestRepository_Log(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	empty := t.TempDir()
	testrepo.Init(t, empty)
	for _, folder := range []string{empty, t.TempDir()} {
		repo := computer.New().Repository(folder)
		if commits, err := repo.Log(ctx, place.Which{}); err != nil || len(commits) != 0 {
			t.Errorf("without a commit there are %+v (%v)", commits, err)
		}
		if first, err := repo.First(ctx); err != nil || first != "" {
			t.Errorf("without a commit the first one is %q (%v)", first, err)
		}
	}

	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	at := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	t.Run("commits", func(t *testing.T) {
		for i, message := range []string{"a+b (1).md: archive", "aab 1xmd: archive", "say\n\nRound: 1\n\x1f", "not a Round: 2"} {
			write(t, folder, "b.txt", message)
			git(t, folder, "add", "b.txt")
			when := at.Add(time.Duration(i) * time.Hour).Format(time.RFC3339)
			git(t, folder, "-c", "user.name=A", "commit", "-q", "-m", message, "--date", when)
		}
	})
	subjects := func(which place.Which) (all []string) {
		t.Helper()
		commits, err := repo.Log(ctx, which)
		must(t, err)
		for _, c := range commits {
			all = append(all, c.Subject)
		}
		return all
	}
	// What a person has set for a search of their own does not count.
	for _, pattern := range []string{"default", "fixed", "basic"} {
		git(t, folder, "config", "grep.patternType", pattern)
		for line, want := range map[string][]string{
			"a+b (1).md: archive": {"a+b (1).md: archive"},
			"Round: ":             {"say"},
		} {
			if got := subjects(place.Which{Line: line}); !slices.Equal(got, want) {
				t.Errorf("with %s, %q begins a line of %q, want %q", pattern, line, got, want)
			}
		}
	}
	if got := subjects(place.Which{Most: 2}); !slices.Equal(got, []string{"not a Round: 2", "say"}) {
		t.Errorf("the last two are %q", got)
	}
	if got := subjects(place.Which{Path: "a.txt"}); len(got) != 1 {
		t.Errorf("%q have changed the first file", got)
	}
	for _, which := range []place.Which{{After: time.Now().Add(time.Hour)}, {Before: time.Now().Add(-time.Hour)}} {
		if got := subjects(which); len(got) != 0 {
			t.Errorf("%+v has %q", which, got)
		}
	}
	commits, err := repo.Log(ctx, place.Which{Line: "Round: "})
	if err != nil || len(commits) != 1 {
		t.Fatalf("%+v (%v)", commits, err)
	}
	if c := commits[0]; c.Hash != git(t, folder, "rev-parse", "HEAD~1") || c.Before != git(t, folder, "rev-parse", "HEAD~2") || time.Since(c.At) > time.Hour || !strings.HasPrefix(c.Message, "say\n\nRound: 1\n") {
		t.Errorf("the commit is %+v", c)
	}
}

func TestRepository_Edited(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	if edited, err := computer.New().Repository(t.TempDir()).Edited(ctx, "."); err != nil || len(edited) != 0 {
		t.Errorf("outside of a repository: %+v (%v)", edited, err)
	}
	folder := testrepo.New(t, "texts/a.md", "a\n")
	commit(t, folder, "texts/gone.md", "gone\n")
	commit(t, folder, "code.go", "code\n")
	repo := computer.New().Repository(folder)
	write(t, folder, "texts/a.md", "b\n")
	write(t, folder, "texts/same.md", "b\n")
	write(t, folder, "code.go", "other\n")
	must(t, os.Remove(filepath.Join(folder, "texts", "gone.md")))
	edited, err := repo.Edited(ctx, "texts")
	must(t, err)
	content := map[string][32]byte{}
	for _, file := range edited {
		content[file.File] = file.Content
	}
	if len(content) != 3 || content["texts/gone.md"] != [32]byte{} || content["texts/a.md"] == [32]byte{} || content["texts/a.md"] != content["texts/same.md"] {
		t.Errorf("edited: %+v", edited)
	}
	two, err := repo.Edited(ctx, "code.go", "texts/a.md")
	must(t, err)
	slices.SortFunc(two, func(a, b place.Edited) int { return strings.Compare(a.File, b.File) })
	if len(two) != 2 || two[0].File != "code.go" || two[1].File != "texts/a.md" {
		t.Errorf("edited at two paths: %+v", two)
	}
	git(t, folder, "update-index", "--force-remove", "code.go")
	write(t, folder, ".git/index", "this is no index of git, and long enough to be read as one")
	if _, err := repo.Edited(ctx, "texts"); err == nil {
		t.Error("what cannot be read is taken for nothing")
	}
}

// A repository of Wallfacer takes commits whatever a person has set for their own.
func TestRepository_Keep(t *testing.T) {
	t.Parallel()
	ctx, folder := t.Context(), t.TempDir()
	repo := computer.New().Repository(folder)
	must(t, repo.Keep(ctx, "nothing yet"))
	begun := testrepo.Tip(t, folder, "HEAD")
	if said := git(t, folder, "log", "--format=%s"); said != "nothing yet" {
		t.Errorf("it begins with %q", said)
	}
	must(t, repo.Keep(ctx, "again"))
	if now := testrepo.Tip(t, folder, "HEAD"); now != begun {
		t.Error("a repository that is there was begun again")
	}
	if signs := git(t, folder, "config", "--bool", "commit.gpgSign"); signs != "false" {
		t.Errorf("commits are signed: %s", signs)
	}
	if err := computer.New().Repository(filepath.Join(folder, "nowhere")).Keep(ctx, "x"); err == nil {
		t.Error("a folder that is not there is a repository")
	}
}

func TestRepository_Save(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "a\n1\n")
	commit(t, folder, "b.txt", "b\n")
	repo := computer.New().Repository(folder)
	// The person has edited the second line, and the edit is to the first.
	write(t, folder, "a.txt", "A\n2\n")
	write(t, folder, "b.txt", "B\n")
	files, err := repo.Save(ctx, place.Saving{
		By: place.Person{Name: "Ada", Email: "ada@example.com"}, Message: "both", Files: []string{"b.txt"},
		Edit: place.Edit{Paths: []string{"a.txt"}, Texts: func(texts map[string]string) map[string]string {
			return map[string]string{"a.txt": strings.Replace(texts["a.txt"], "a", "A", 1)}
		}},
	})
	slices.Sort(files)
	if err != nil || !slices.Equal(files, []string{"a.txt", "b.txt"}) {
		t.Errorf("%q are committed (%v)", files, err)
	}
	if text, _ := repo.Text(ctx, "HEAD", "a.txt"); string(text) != "A\n1\n" {
		t.Errorf("the commit has %q", text)
	}
	if by := git(t, folder, "log", "-1", "--format=%an %ae"); by != "Ada ada@example.com" {
		t.Errorf("the commit is from %q", by)
	}
	git(t, folder, "config", "user.name", "Grace")
	git(t, folder, "config", "user.email", "grace@example.com")
	if who := repo.Person(ctx); who != (place.Person{Name: "Grace", Email: "grace@example.com"}) {
		t.Errorf("%+v works here", who)
	}
	write(t, folder, "b.txt", "b\n")
	_, err = repo.Save(ctx, place.Saving{Message: "mine", Files: []string{"b.txt"}})
	must(t, err)
	if by := git(t, folder, "log", "-1", "--format=%an"); by != "Grace" {
		t.Errorf("without a person the commit is from %q", by)
	}
}

func TestRepository_Revert(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	folder := testrepo.New(t, "a.txt", "1\n")
	repo := computer.New().Repository(folder)
	second := commit(t, folder, "a.txt", "2\n")
	write(t, folder, "a.txt", "mine\n")
	files, err := repo.Revert(ctx, second, "undo")
	if !errors.Is(err, place.ErrEditsStashed) || errors.Is(err, place.ErrChangedSince) || !slices.Equal(files, []string{"a.txt"}) {
		t.Errorf("with an edit that does not fit: %q (%v)", files, err)
	}
	if text, _ := repo.Text(ctx, "HEAD", "a.txt"); string(text) != "1\n" {
		t.Errorf("the commit has %q", text)
	}
	git(t, folder, "stash", "drop", "-q")
	third := commit(t, folder, "a.txt", "3\n")
	commit(t, folder, "a.txt", "4\n")
	_, err = repo.Revert(ctx, third, "undo")
	if !errors.Is(err, place.ErrChangedSince) || errors.Is(err, place.ErrEditsStashed) {
		t.Errorf("after a later change: %v", err)
	}
	if _, err := repo.Revert(ctx, strings.Repeat("0", 40), "undo"); err == nil || errors.Is(err, place.ErrChangedSince) {
		t.Errorf("a commit that is not here: %v", err)
	}
}

// TestRepository_TopTextThatIsTooLong checks that a file is refused when it has more than was asked
// for, and that every version of it is told from the others, in a commit and on the disk.
func TestRepository_TopTextThatIsTooLong(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, "rules.yaml", "first")
	at := computer.New().Repository(dir)
	seen := map[string]bool{}
	for _, text := range []string{"first", "other"} {
		write(t, dir, "rules.yaml", text)
		testrepo.Git(t, dir, "commit", "-q", "--allow-empty", "-a", "-m", text)
		for _, in := range []string{testrepo.Git(t, dir, "rev-parse", "HEAD"), ""} {
			if got, err := at.TopText(t.Context(), in, "rules.yaml", len(text)); err != nil || string(got) != text {
				t.Errorf("as long as allowed, %q has %q, %v", in, got, err)
			}
			_, err := at.TopText(t.Context(), in, "rules.yaml", len(text)-1)
			long, ok := errors.AsType[*place.TooLong](err)
			if !ok || long.Error() != "the file is too long" || seen[long.Version] {
				t.Fatalf("one byte too long, %q leads to %v, want a version of its own", in, err)
			}
			seen[long.Version] = true
		}
	}
}
