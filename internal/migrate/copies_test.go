// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// homeIn is homeWith for a folder with this name in the home folder.
func homeIn(t *testing.T, name string, files map[string]string) home {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	h := home{t, backup.Place{}}.at(filepath.Join(dir, name))
	h.write(files)
	return h
}

func (h home) at(config string) home {
	return home{h.T, backup.Place{Config: config, Data: filepath.Join(config, "data"), EnvFile: filepath.Join(config, ".env")}}
}

// moved gives the folder another name beside the one that it has.
func (h home) moved(name string) home {
	h.Helper()
	now := h.at(filepath.Join(filepath.Dir(h.Config), name))
	h.must(os.Rename(h.Config, now.Config))
	return now
}

func (h home) git(dir string, args ...string) string {
	h.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		h.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// working is a task that is stored in the form of version 0.8 or of the present one, with a
// file that is staged and not committed.
func working(t *testing.T, name string, asWorktree bool) (h home, folder string) {
	t.Helper()
	folder = testrepo.New(t, "app.txt", "app\n")
	h = homeIn(t, name, map[string]string{"workspaces.json": aList})
	copied := h.path("worktrees/" + aTask + "/app")
	h.write(map[string]string{taskPath + "task.json": fmt.Sprintf(
		`{"id":%q,"prompt":"Do it","status":"waiting","branch_name":"task/11111111","worktree_paths":{%q:%q},"review_session_dir":%q}`,
		aTask, folder, copied, h.path("worktrees/"+aTask+"/.review/one"),
	)})
	if asWorktree {
		h.git(folder, "worktree", "add", "-q", "-b", "task/11111111", copied)
	} else {
		h.migrated()
		h.must(workcopy.Copy{Folder: folder, Dir: copied}.Make(t.Context(), "task/11111111", h.git(folder, "rev-parse", "HEAD")))
	}
	h.must(os.WriteFile(filepath.Join(copied, "staged.txt"), []byte("staged\n"), 0o644))
	h.git(copied, "add", "staged.txt")
	return h, folder
}

// works reports what is wrong with the task that working has made.
func (h home) works(folder string) {
	h.Helper()
	_, task := h.task()
	copied := h.path("worktrees/" + aTask + "/app")
	if task.WorktreePaths[folder] != copied || task.ReviewSessionDir != h.path("worktrees/"+aTask+"/.review/one") {
		h.Fatalf("the task has its copy at %v and its review at %s, want them in %s", task.WorktreePaths, task.ReviewSessionDir, h.Config)
	}
	if is := h.git(copied, "status", "--porcelain"); is != "A  staged.txt" {
		h.Errorf("changed in the copy = %q", is)
	}
	h.git(folder, "worktree", "prune")
	h.must(workcopy.Copy{Folder: folder, Dir: copied}.Adopt(h.Context(), "task/11111111", h.git(folder, "rev-parse", "HEAD")))
	if is := h.git(copied, "status", "--porcelain"); is != "A  staged.txt" {
		h.Errorf("changed in the copy after the task went on = %q", is)
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		h.Errorf("due = %v, %v after everything was converted", due, err)
	}
}

func TestTasksFindTheirCopiesAfterAMove(t *testing.T) {
	for name, asWorktree := range map[string]bool{"of version 0.8": true, "of a later one": false} {
		t.Run(name, func(t *testing.T) {
			h, folder := working(t, product.OldFolder, asWorktree)
			h.moved(product.Folder).migrated().works(folder)
		})
		t.Run(name+", after a start with the old folder", func(t *testing.T) {
			h, folder := working(t, product.OldFolder, asWorktree)
			h.migrated().works(folder)
			h.moved(product.Folder).migrated().works(folder)
		})
		t.Run(name+", in a folder that a person has chosen", func(t *testing.T) {
			h, folder := working(t, "mine", asWorktree)
			h.migrated().moved("other").migrated().works(folder)
		})
	}
}

// The tasks can be in a folder of their own, which stays where it is.
func TestTasksElsewhereFindTheirCopies(t *testing.T) {
	h, folder := working(t, product.OldFolder, true)
	data := filepath.Join(t.TempDir(), "tasks")
	h.must(os.Rename(h.Data, data))
	now := h.moved(product.Folder)
	now.Data = data
	now.migrated().works(folder)
}

// Tasks belong to the folder with which they were made for as long as it is there.
func TestTasksKeepTheirCopiesBesideAnotherFolder(t *testing.T) {
	beside := func(h home) {
		other := h.at(filepath.Join(filepath.Dir(h.Config), "other"))
		other.Data = h.Data
		other.write(map[string]string{"worktrees/.keep": ""}) // which every start makes
		other.migrated()
	}
	t.Run("of version 0.8", func(t *testing.T) {
		h, folder := working(t, "mine", true)
		beside(h)
		h.migrated().works(folder)
	})
	t.Run("of a later one", func(t *testing.T) {
		h, folder := working(t, "mine", false)
		beside(h)
		h.works(folder)
		h.moved("later").migrated().works(folder)
	})
}

// A start can end at any moment. What the next one finds is a part of what had to be done.
func TestAMoveThatWasCutOffIsFinished(t *testing.T) {
	for name, cut := range map[string]func(h home, folder string){
		"after the rename": func(home, string) {},
		"after git was told": func(h home, folder string) {
			now := h.path("worktrees/" + aTask + "/app")
			was := filepath.Join(filepath.Dir(h.Config), product.OldFolder, "worktrees", aTask, "app")
			h.must(workcopy.Copy{Folder: folder, Dir: now}.MovedFrom(h.Context(), was))
		},
		"before it was noted": func(h home, _ string) {
			number := h.read("data/format.json")
			h.migrated()
			h.write(map[string]string{"data/format.json": number})
			h.must(os.Remove(filepath.Join(filepath.Dir(h.Config), product.OldFolder)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, folder := working(t, product.OldFolder, false)
			h = h.moved(product.Folder)
			cut(h, folder)
			h.migrated().works(folder)
			if note, err := os.ReadFile(filepath.Join(filepath.Dir(h.Config), product.OldFolder)); err != nil || !strings.Contains(string(note), h.Config) {
				t.Errorf("in the place of the old folder is %q, %v, want a file that names the new one", note, err)
			}
		})
	}
}

// Nobody has moved a folder that is somewhere else, or one that was made with its present name.
func TestThereIsANoteOnlyForAFolderThatHasMoved(t *testing.T) {
	for name, h := range map[string]func(t *testing.T) home{
		"a folder of the person": func(t *testing.T) home {
			h, _ := working(t, "mine", true)
			return h.moved("other")
		},
		"a new one": func(t *testing.T) home { return homeIn(t, product.Folder, map[string]string{".env": ""}) },
	} {
		t.Run(name, func(t *testing.T) {
			h := h(t).migrated()
			if _, err := os.Lstat(filepath.Join(filepath.Dir(h.Config), product.OldFolder)); err == nil {
				t.Error("there is something in the place of the old folder")
			}
		})
	}
}

// The files of a task whose repository is away are found again when it is back.
func TestATaskWithoutItsRepositoryIsNoReasonNotToStart(t *testing.T) {
	h, folder := working(t, product.OldFolder, true)
	h.must(os.Rename(folder, folder+"-away"))
	now := h.moved(product.Folder).migrated()
	h.must(os.Rename(folder+"-away", folder))
	copied := now.path("worktrees/" + aTask + "/app")
	h.must(workcopy.Copy{Folder: folder, Dir: copied}.Adopt(t.Context(), "task/11111111", h.git(folder, "rev-parse", "HEAD")))
	if is := now.git(copied, "status", "--porcelain"); is != "A  staged.txt" {
		t.Errorf("changed in the copy = %q", is)
	}
}

// Only what is among the copies of the task itself has moved with them.
func TestOtherPathsOfATaskStay(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	other := filepath.Join(gone, uuid.NewString(), "app")
	_, _, task := taskFrom(t, fmt.Sprintf(`,"worktree_paths":{"/code":%q}`, other), nil)
	if is := task.WorktreePaths["/code"]; is != other {
		t.Errorf("the copy is at %s, want %s", is, other)
	}
}
