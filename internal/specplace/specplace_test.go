// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package specplace_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// write has a keeper of its own put a spec into the app.
func write(t *testing.T, configDir, folder, path, text string) spec.Place {
	t.Helper()
	keeper := specplace.New(computer.New(), configDir)
	place := keeper.InApp(folder)
	if err := keeper.Ready(t.Context(), place); err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, filepath.Dir(place.Dir), path, text)
	return place
}

func TestKeeper_Of(t *testing.T) {
	const app = "" // the specs are in the app
	own := func(folder string) *specplace.Choice { return &specplace.Choice{Folder: folder} }
	for name, tc := range map[string]struct {
		inRepo, inApp bool
		choices       specplace.Choices
		want          string
	}{
		"nothing chosen, nothing there":           {want: app},
		"a repository with specs stays as it is":  {inRepo: true, want: "specs"},
		"also when all others have another":       {inRepo: true, choices: specplace.Choices{Workspace: *own("design")}, want: "specs"},
		"the workspace has a folder":              {choices: specplace.Choices{Workspace: *own("design")}, want: "design"},
		"specs in the app are not hidden by it":   {inApp: true, choices: specplace.Choices{Workspace: *own("design")}, want: app},
		"nor by a folder that arrives":            {inApp: true, inRepo: true, want: app},
		"the repository has a folder of its own":  {inRepo: true, choices: specplace.Choices{Own: own("docs/specs")}, want: "docs/specs"},
		"the repository goes to the app":          {inRepo: true, choices: specplace.Choices{Own: own("")}, want: app},
		"which counts more than for all together": {choices: specplace.Choices{Workspace: *own("design"), Own: own("")}, want: app},
	} {
		t.Run(name, func(t *testing.T) {
			folder, configDir := spectest.Repo(t), t.TempDir()
			if tc.inRepo {
				spectest.Write(t, folder, "specs/local/a.md", "# A\n")
			}
			if tc.inApp {
				write(t, configDir, folder, "specs/local/b.md", "# B\n")
			}
			got := specplace.New(computer.New(), configDir).Of(folder, tc.choices)
			if within, _ := got.Within(); got.Folder != folder || within != tc.want || got.Outside() != (tc.want == app) {
				t.Errorf("the specs are in %+v, want %q", got, tc.want)
			}
		})
	}
}

// TestKeeper_LooksOnly holds that nobody finds something in the app who has only looked.
func TestKeeper_LooksOnly(t *testing.T) {
	configDir := t.TempDir()
	keeper := specplace.New(computer.New(), configDir)
	place := keeper.Of(spectest.Repo(t), specplace.Choices{})
	if _, err := place.Tree(); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(configDir); err != nil || len(left) != 0 {
		t.Errorf("the app has %v, %v; want nothing", left, err)
	}
}

// TestKeeper_Versions holds that the app has versions of the specs, whatever the person has set
// for git, and that the repository hears nothing of them.
func TestKeeper_Versions(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(settings, []byte("[commit]\n\tgpgSign = true\n[gpg]\n\tprogram = false\n[core]\n\thooksPath = /nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	folder, configDir := spectest.Repo(t), t.TempDir()
	place := write(t, configDir, folder, "specs/local/a.md", "one\n")
	for _, text := range []string{"one\n", "two\n"} {
		spectest.Write(t, filepath.Dir(place.Dir), "specs/local/a.md", text)
		if files, err := place.Commit(t.Context(), place.Person(t.Context()), "specs: "+text, []string{"specs/local/a.md"}, spec.Change{}); err != nil || !slices.Equal(files, []string{"specs/local/a.md"}) {
			t.Fatalf("commit %q: %v, %v", text, files, err)
		}
	}
	if _, err := place.Revert(t.Context(), "HEAD", "specs: back"); err != nil {
		t.Fatal(err)
	}
	if got := spectest.Read(t, place.Dir, "local/a.md"); got != "one\n" {
		t.Errorf("the spec has %q, want what it had before", got)
	}
	if got := spectest.Git(t, folder, "status", "--porcelain"); got != "" {
		t.Errorf("the repository has %q", got)
	}
}

func TestKeeper_ReadyWithFewStartsOfGit(t *testing.T) {
	folder, keeper := spectest.Repo(t), specplace.New(computer.New(), t.TempDir())
	place := keeper.InApp(folder)
	ready := func(t *testing.T) {
		if err := keeper.Ready(t.Context(), place); err != nil {
			t.Fatal(err)
		}
	}
	if got := testrepo.Starts(t, ready); !slices.Equal(got, []string{"rev-list", "init", "commit"}) {
		t.Errorf("it took %q", got)
	}
	if got := testrepo.Starts(t, ready); len(got) != 0 {
		t.Errorf("when it is ready, it took %q", got)
	}
}

// TestKeeper_RepositoryMoves holds that the specs follow a repository that lies elsewhere now,
// and that no repository gets those of another one.
func TestKeeper_RepositoryMoves(t *testing.T) {
	for name, tc := range map[string]struct {
		folder func(t *testing.T) string
		to     string // the name of the folder afterwards
		stays  bool   // a copy stays where it was
		found  bool
	}{
		"renamed":                    {folder: spectest.Repo, to: "other", found: true},
		"copied":                     {folder: spectest.Repo, to: "other", stays: true},
		"without git, moved":         {folder: func(t *testing.T) string { return filepath.Join(t.TempDir(), "app") }, to: "app", found: true},
		"without git, another name":  {folder: func(t *testing.T) string { return filepath.Join(t.TempDir(), "app") }, to: "other"},
		"another one of the name":    {folder: spectest.Repo, to: "new"},
		"another one at its place":   {folder: spectest.Repo, to: "", stays: true, found: true},
		"one with no commit, no git": {folder: func(t *testing.T) string { return filepath.Join(t.TempDir(), "x") }, to: "y"},
	} {
		t.Run(name, func(t *testing.T) {
			folder, configDir := tc.folder(t), t.TempDir()
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, configDir, folder, "specs/local/a.md", "# A\n")
			now := folder
			switch {
			case tc.to == "new":
				if err := os.RemoveAll(folder); err != nil {
					t.Fatal(err)
				}
				now = filepath.Join(t.TempDir(), filepath.Base(folder))
				if err := os.MkdirAll(now, 0o755); err != nil {
					t.Fatal(err)
				}
				spectest.Git(t, now, "init", "--quiet")
				spectest.Git(t, now, "-c", "user.name=x", "-c", "user.email=x@x", "commit", "--quiet", "--allow-empty", "-m", "another")
			case tc.to != "":
				now = filepath.Join(t.TempDir(), tc.to)
				if err := os.CopyFS(now, os.DirFS(folder)); err != nil {
					t.Fatal(err)
				}
				if !tc.stays {
					if err := os.RemoveAll(folder); err != nil {
						t.Fatal(err)
					}
				}
			}
			for range 2 { // the second time it is written down
				place := specplace.New(computer.New(), configDir).Of(now, specplace.Choices{})
				if got := place.HasFiles(); got != tc.found {
					t.Errorf("specs found: %v, want %v", got, tc.found)
				}
			}
		})
	}
}

// TestKeeper_AnotherAtTheOldPlace holds that a repository which comes to where another one was has
// specs of its own, and that both keep theirs.
func TestKeeper_AnotherAtTheOldPlace(t *testing.T) {
	first, configDir := spectest.Repo(t), t.TempDir()
	write(t, configDir, first, "specs/local/first.md", "# First\n")
	moved := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(first, moved); err != nil {
		t.Fatal(err)
	}
	if !specplace.New(computer.New(), configDir).Of(moved, specplace.Choices{}).HasFiles() {
		t.Fatal("the specs did not follow the repository")
	}
	if err := os.MkdirAll(first, 0o755); err != nil {
		t.Fatal(err)
	}
	spectest.Git(t, first, "init", "--quiet") // which has no commit yet
	write(t, configDir, first, "specs/local/second.md", "# Second\n")

	keeper := specplace.New(computer.New(), configDir)
	for folder, want := range map[string]string{moved: "first.md", first: "second.md"} {
		files, err := os.ReadDir(filepath.Dir(keeper.InApp(folder).File("specs/local/" + want)))
		if err != nil || len(files) != 1 || files[0].Name() != want {
			t.Errorf("%s has %v, %v; want only %s", folder, files, err, want)
		}
	}
}

// TestKeeper_UnreadableRecord holds that the specs of the others are found when nobody can say
// whose those in one directory are.
func TestKeeper_UnreadableRecord(t *testing.T) {
	folder, broken, configDir := spectest.Repo(t), spectest.Repo(t), t.TempDir()
	write(t, configDir, folder, "specs/local/a.md", "# A\n")
	record := filepath.Join(filepath.Dir(write(t, configDir, broken, "specs/local/b.md", "# B\n").Dir), "folder.json")
	if err := os.WriteFile(record, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	keeper := specplace.New(computer.New(), configDir)
	for _, of := range []string{folder, broken} { // which is still where its name says
		if !keeper.InApp(of).HasFiles() {
			t.Errorf("the specs of %s are not found", of)
		}
	}
}

// TestKeeper_NotReady holds that specs which cannot be kept are an error before anybody writes.
func TestKeeper_NotReady(t *testing.T) {
	for name, block := range map[string]func(root string) error{
		"no place for the directory": func(root string) error { return os.WriteFile(filepath.Dir(root), nil, 0o644) },
		"no versions": func(root string) error {
			return errors.Join(os.MkdirAll(root, 0o755), os.WriteFile(filepath.Join(root, ".git"), []byte("no repository"), 0o644))
		},
	} {
		t.Run(name, func(t *testing.T) {
			keeper := specplace.New(computer.New(), t.TempDir())
			place := keeper.InApp(spectest.Repo(t))
			if err := block(filepath.Dir(place.Dir)); err != nil {
				t.Fatal(err)
			}
			if err := keeper.Ready(t.Context(), place); err == nil {
				t.Error("it is ready")
			}
		})
	}
}

// TestKeeper_Restored holds that a backup has the specs with their versions, also for a computer
// where the repository is elsewhere.
func TestKeeper_Restored(t *testing.T) {
	folder, configDir := spectest.Repo(t), t.TempDir()
	const path = "specs/local/a.md"
	place := write(t, configDir, folder, path, "# A\n")
	for _, text := range []string{"# A\n", "# B\n"} {
		spectest.Write(t, filepath.Dir(place.Dir), path, text)
		if _, err := place.Commit(t.Context(), place.Person(t.Context()), "write "+text, []string{path}, spec.Change{}); err != nil {
			t.Fatal(err)
		}
	}
	made, err := backup.Write(t.Context(), backup.Place{Config: configDir, Data: filepath.Join(configDir, "data"), EnvFile: filepath.Join(configDir, ".env")}, filepath.Join(t.TempDir(), "b.zip"), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}
	there := t.TempDir()
	if _, err := backup.Restore(t.Context(), backup.Place{Config: there, Data: filepath.Join(there, "data"), EnvFile: filepath.Join(there, ".env")}, made.File); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	if err := os.Rename(folder, clone); err != nil {
		t.Fatal(err)
	}
	restored := specplace.New(computer.New(), there).Of(clone, specplace.Choices{})
	at, err := gitref.Tip(t.Context(), restored.Versioned(), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restored.Revert(t.Context(), at, "back"); err != nil {
		t.Fatal(err)
	}
	if text, err := os.ReadFile(restored.File(path)); err != nil || string(text) != "# A\n" {
		t.Errorf("the version before is %q, %v", text, err)
	}
}

func TestKeeper_Forget(t *testing.T) {
	folder, other, configDir := spectest.Repo(t), spectest.Repo(t), t.TempDir()
	write(t, configDir, folder, "specs/local/a.md", "# A\n")
	write(t, configDir, other, "specs/local/b.md", "# B\n")
	keeper := specplace.New(computer.New(), configDir)
	if err := keeper.Forget(folder); err != nil {
		t.Fatal(err)
	}
	if keeper.InApp(folder).HasFiles() || !keeper.InApp(other).HasFiles() {
		t.Error("the app has other specs than those of the other repository")
	}
}

func TestChoice_Tidy(t *testing.T) {
	for folder, want := range map[string]string{
		"": "", " specs/": "specs", "specs ": "specs", "docs/specs": "docs/specs", "./design": "design", ".hidden": ".hidden",
	} {
		if got, err := (specplace.Choice{Folder: folder}).Tidy(); err != nil || got.Folder != want {
			t.Errorf("%q is stored as %q, %v; want %q", folder, got.Folder, err, want)
		}
	}
	for _, folder := range []string{".", "/etc", "..", "../other", "a/../..", ".git", ".git/specs", "a/.GIT", ".wallfacer", ".latere", "a/.latere/specs"} {
		if got, err := (specplace.Choice{Folder: folder}).Tidy(); !errors.Is(err, specplace.ErrFolder) {
			t.Errorf("%q is stored as %q, %v; want it refused", folder, got.Folder, err)
		}
	}
}
