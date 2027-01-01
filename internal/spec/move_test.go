// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/specplace"
)

// kept has two specs and a roadmap of a repository in the app.
func kept(t *testing.T) (repo string, app spec.Place) {
	t.Helper()
	repo = spectest.Repo(t)
	keeper := specplace.New(computer.New(), t.TempDir())
	app = keeper.Of(repo, specplace.Choices{})
	if err := keeper.Ready(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	files := []string{"specs/README.md", "specs/local/a.md", "specs/.archive/local/b.md"}
	for _, file := range files {
		spectest.Write(t, filepath.Dir(app.Dir), file, "# "+file+"\n\n- one\n")
	}
	if _, err := app.Commit(t.Context(), app.Person(t.Context()), "specs: write some", files, spec.Change{}); err != nil {
		t.Fatal(err)
	}
	return repo, app
}

func settled() error { return nil }

// filesBelow lists the files of a directory, without those of git.
func filesBelow(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case !d.IsDir():
			rel, err := filepath.Rel(dir, path)
			files = append(files, filepath.ToSlash(rel))
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestMove(t *testing.T) {
	repo, app := kept(t)
	spectest.Write(t, repo, "draft.txt", "of the person")
	to := spectest.At(repo, "docs/specs")
	settle := func() error {
		if !app.HasFiles() || !to.HasFiles() {
			t.Error("the choice is stored while the files are not in both places")
		}
		return nil
	}
	moved, err := spec.Move(t.Context(), app, to, settle)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"docs/specs/.archive/local/b.md", "docs/specs/README.md", "docs/specs/local/a.md"}
	slices.Sort(moved.Files)
	if moved.Specs != 2 || !slices.Equal(moved.Files, want) {
		t.Errorf("moved %+v, want 2 specs as %v", moved, want)
	}
	if got := spectest.Read(t, repo, "docs/specs/local/a.md"); got != "# specs/local/a.md\n\n- one\n" {
		t.Errorf("the spec has the text %q now", got)
	}
	if got := strings.Fields(spectest.Git(t, repo, "show", "--name-only", "--format=", "HEAD")); !slices.Equal(got, want) {
		t.Errorf("the commit has %v, want %v and nothing of the person", got, want)
	}
	if got := spectest.Git(t, repo, "status", "--porcelain"); got != "?? draft.txt" {
		t.Errorf("not committed: %q, want only the file of the person", got)
	}
	if app.HasFiles() {
		t.Error("the specs are in the app too")
	}
	if got := spectest.Git(t, app.Versioned(), "log", "--format=%s", "--", "specs/local/a.md"); got != "specs: moved to the repository\nspecs: write some" {
		t.Errorf("the versions in the app are %q", got)
	}

	at := spectest.Git(t, repo, "rev-parse", "HEAD")
	again, err := spec.Move(t.Context(), app, to, func() error { return errors.New("asked again") })
	if err != nil || again.Specs != 0 || spectest.Git(t, repo, "rev-parse", "HEAD") != at {
		t.Errorf("a second move does %+v, %v; want nothing", again, err)
	}
}

// TestMove_NothingOrAll holds that a move which cannot be done leaves both places as they were.
func TestMove_NothingOrAll(t *testing.T) {
	full := errors.New("the disk is full")
	for name, tc := range map[string]struct {
		dir     string
		before  func(t *testing.T, repo string)
		settle  func() error
		refused func(error) bool
	}{
		"another text is there": {
			dir:    "specs",
			before: func(t *testing.T, repo string) { spectest.Write(t, repo, "specs/local/a.md", "another\n") },
			refused: func(err error) bool {
				taken, ok := errors.AsType[*spec.TakenError](err)
				return ok && slices.Equal(taken.Files, []string{"specs/local/a.md"})
			},
		},
		"a file cannot be written": {
			dir: "specs",
			before: func(t *testing.T, repo string) {
				spectest.Write(t, repo, "specs/local/other.md", "of the person\n")
				if err := os.Symlink("nowhere", filepath.Join(repo, "specs/local/a.md")); err != nil {
					t.Skip("no links here")
				}
			},
			refused: func(err error) bool { return errors.Is(err, spec.ErrNotWritten) },
		},
		"the choice is not stored": {
			dir:     "docs/specs",
			settle:  func() error { return full },
			refused: func(err error) bool { return errors.Is(err, full) },
		},
		"git ignores the folder": {
			dir:     "private",
			before:  func(t *testing.T, repo string) { spectest.Write(t, repo, ".gitignore", "private\n") },
			refused: func(err error) bool { return errors.Is(err, spec.ErrIgnored) },
		},
		"a link leads out": {
			dir: "out/specs",
			before: func(t *testing.T, repo string) {
				if err := os.Symlink(t.TempDir(), filepath.Join(repo, "out")); err != nil {
					t.Skip("no links here")
				}
			},
			refused: func(err error) bool { return errors.Is(err, spec.ErrLeadsOut) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo, app := kept(t)
			if tc.before != nil {
				tc.before(t, repo)
			}
			if tc.settle == nil {
				tc.settle = settled
			}
			inRepo, inApp := filesBelow(t, repo), filesBelow(t, app.Dir)
			if _, err := spec.Move(t.Context(), app, spectest.At(repo, tc.dir), tc.settle); !tc.refused(err) {
				t.Errorf("the move ends with %v", err)
			}
			if got := filesBelow(t, repo); !slices.Equal(got, inRepo) {
				t.Errorf("the repository has %v, want %v", got, inRepo)
			}
			if got := filesBelow(t, app.Dir); !slices.Equal(got, inApp) {
				t.Errorf("the app has %v, want %v", got, inApp)
			}
			if _, err := os.Stat(filepath.Join(repo, "docs")); err == nil {
				t.Error("an empty folder is left")
			}
		})
	}
}

// TestMove_GoesOn holds that a move which ended after the files were written is finished by the
// next one, and that the roadmap of the repository gets that of the app once.
func TestMove_GoesOn(t *testing.T) {
	repo, app := kept(t)
	to := spectest.At(repo, spec.Usual)
	spectest.Write(t, repo, "specs/README.md", "# Ours\n\n- two\n")
	spectest.Write(t, repo, "specs/local/a.md", "# specs/local/a.md\n\n- one\n")
	for range 2 {
		if _, err := spec.Move(t.Context(), app, to, settled); err != nil {
			t.Fatal(err)
		}
		if got, want := spectest.Read(t, repo, "specs/README.md"), "# Ours\n\n- two\n\n- one\n"; got != want {
			t.Errorf("the roadmap is %q, want %q", got, want)
		}
		spectest.Write(t, filepath.Dir(app.Dir), "specs/README.md", "# specs/README.md\n\n- one\n")
	}
	if got := spectest.Read(t, repo, "specs/.archive/local/b.md"); got == "" {
		t.Error("the archived spec was not moved")
	}
}

// TestMove_WithoutGit holds that specs can be moved into a folder that is no repository.
func TestMove_WithoutGit(t *testing.T) {
	folder, keeper := t.TempDir(), specplace.New(computer.New(), t.TempDir())
	app := keeper.Of(folder, specplace.Choices{})
	spectest.Write(t, filepath.Dir(app.Dir), "specs/local/a.md", "# A\n")
	if _, err := spec.Move(t.Context(), app, spectest.At(folder, "design"), settled); err != nil {
		t.Fatal(err)
	}
	if got := filesBelow(t, folder); !slices.Equal(got, []string{"design/local/a.md"}) {
		t.Errorf("the folder has %v", got)
	}
}
