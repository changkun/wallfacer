// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// putAway puts the files of a task away, which has to work.
func (b *bench) putAway(task *store.Task, wt string) {
	b.t.Helper()
	if err := b.PutFilesAway(b.t.Context(), task.ID); err != nil {
		b.t.Fatal(err)
	}
	if exists(wt) {
		b.t.Fatalf("%s is still there", wt)
	}
}

// halfDone gives a working copy a commit, two changes that are in none, and a file that git
// ignores.
func halfDone(t *testing.T, wt string) {
	t.Helper()
	commit(t, wt, ".gitignore", "installed\n")
	commit(t, wt, "work.txt", "work")
	writeFile(t, filepath.Join(wt, "work.txt"), "more work")
	writeFile(t, filepath.Join(wt, "db", "new.sql"), "new")
	writeFile(t, filepath.Join(wt, "installed"), "a package")
}

// TestFiles_ATaskGoesOnWithoutThem puts the files of a task away and lets it go on in each way.
func TestFiles_ATaskGoesOnWithoutThem(t *testing.T) {
	t.Parallel()
	for name, goesOn := range map[string]func(b *bench, task *store.Task) *store.Task{
		"it is told something": func(b *bench, task *store.Task) *store.Task { return b.tell(task, "go on") },
		"it is synced": func(b *bench, task *store.Task) *store.Task {
			b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
			return b.task(task)
		},
		"somebody uses them": func(b *bench, task *store.Task) *store.Task {
			release, err := b.UseFiles(b.task(task))
			if err != nil {
				b.t.Fatal(err)
			}
			b.t.Cleanup(release)
			return b.task(task)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			b := newBench(t, []string{repo}, always(says("done")))
			task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
			halfDone(t, wt)
			before := git(t, wt, "status", "--porcelain")
			b.putAway(task, wt)
			commit(t, repo, "of-others.txt", "others")
			if got := goesOn(b, task); got.Status != store.TaskStatusWaiting {
				t.Fatalf("the task is %s: %s", got.Status, b.events(task, store.EventTypeError))
			}
			if got := git(t, wt, "status", "--porcelain"); got != before {
				t.Errorf("git says\n%s\nwant\n%s", got, before)
			}
			if got := readFile(filepath.Join(wt, "work.txt")); got != "more work" {
				t.Errorf("the changed file has %q", got)
			}
			if exists(filepath.Join(wt, "installed")) {
				t.Error("what git ignores is there again")
			}
			if said := b.events(task, store.EventTypeSystem); !strings.Contains(said, "deleted to free disk space") {
				t.Errorf("the timeline says %s", said)
			}
		})
	}
}

func TestFiles_WorkLandsWithoutThem(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, always(says("tasks: the work is done")))
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	halfDone(t, wt)
	b.putAway(task, wt)
	wantDone(t, b.land(task))
	if work, more := readFile(filepath.Join(repo, "work.txt")), readFile(filepath.Join(repo, "db", "new.sql")); work != "more work" || more != "new" {
		t.Errorf("%q and %q landed", work, more)
	}
}

// TestFiles_ThePersonSeesTheSame checks what is read of the work while the files are away.
func TestFiles_ThePersonSeesTheSame(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := looksAt(t, shipchoice.Shipping{Land: shipchoice.LandHere}, repo)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	halfDone(t, wt)
	before := b.toLookAt(task)
	if len(before) != 1 || before[0].Path != "db/new.sql" {
		t.Fatalf("a person looks at %+v", before)
	}
	b.putAway(task, wt)
	if after := b.toLookAt(task); !slices.Equal(after, before) {
		t.Errorf("a person looks at %+v, which was %+v", after, before)
	}
}

// TestFiles_Stay checks the tasks whose files could not come back, or are used.
func TestFiles_Stay(t *testing.T) {
	t.Parallel()
	repo, plain := runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(plain, "a.txt"), "a")
	b := newBench(t, []string{repo}, nil)
	inUse := func(err error) bool { return errors.Is(err, runner.ErrFilesInUse) }
	for name, c := range map[string]struct {
		status  store.TaskStatus
		prepare func(task *store.Task, wt string)
		why     func(error) bool
	}{
		"an agent works": {status: store.TaskStatusInProgress, why: inUse},
		"the work lands": {status: store.TaskStatusCommitting, why: inUse},
		"somebody uses it": {
			prepare: func(task *store.Task, _ string) {
				release, err := b.UseFiles(b.task(task))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(release)
			},
			why: inUse,
		},
		"a preview runs": {
			prepare: func(task *store.Task, wt string) {
				app := preview.Program{Name: "web", Folder: repo, Start: previewtest.App("silent")}.In(wt)
				if err := b.Previews().Start(preview.Key{Workspace: "w", Of: task.ID.String()}, preview.App{Programs: []preview.Place{app}}); err != nil {
					t.Fatal(err)
				}
			},
			why: inUse,
		},
		"a repository inside": {
			prepare: func(_ *store.Task, wt string) {
				git(t, wt, "init", "-q", "inside")
				writeFile(t, filepath.Join(wt, "inside", "a"), "a")
			},
			why: func(err error) bool { _, ok := errors.AsType[*place.Nested](err); return ok },
		},
		"a merge half way": {
			prepare: func(_ *store.Task, wt string) {
				writeFile(t, filepath.Join(git(t, wt, "rev-parse", "--absolute-git-dir"), "MERGE_HEAD"), testrepo.Tip(t, wt, "HEAD")+"\n")
			},
			why: func(err error) bool { _, ok := errors.AsType[*place.Unfinished](err); return ok },
		},
	} {
		t.Run(name, func(t *testing.T) {
			status := c.status
			if status == "" {
				status = store.TaskStatusWaiting
			}
			task, wt := b.addWorktreeTask(status)
			if c.prepare != nil {
				c.prepare(task, wt)
			}
			if err := b.PutFilesAway(t.Context(), task.ID); !c.why(err) {
				t.Errorf("the answer is %v", err)
			}
			if !exists(wt) {
				t.Error("the files are gone")
			}
		})
	}
	t.Run("a folder without git", func(t *testing.T) {
		b := newBench(t, []string{plain}, nil)
		task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
		if err := b.PutFilesAway(t.Context(), task.ID); !errors.Is(err, place.ErrFilesOnlyHere) {
			t.Errorf("the answer is %v", err)
		}
		if !exists(wt) {
			t.Error("the files are gone")
		}
	})
}

// TestFiles_CannotComeOrGo asks for the files of tasks that have none, and puts them away twice.
func TestFiles_CannotComeOrGo(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	b.putAway(task, wt)
	b.putAway(task, wt)
	if said := b.events(task, store.EventTypeSystem); strings.Count(said, "deleted to free disk space") != 1 {
		t.Errorf("the timeline says %s, want one deletion", said)
	}
	if err := b.PutFilesAway(t.Context(), uuid.New()); !errors.Is(err, store.ErrTaskNotFound) {
		t.Errorf("for a task that is not there, the answer is %v", err)
	}
	lost, at := b.addWorktreeTask(store.TaskStatusWaiting)
	lose(t, at)
	if _, err := b.UseFiles(b.task(lost)); err == nil {
		t.Error("the files of a task whose folder is gone can be used")
	}
	if release, err := b.UseFiles(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})); err != nil {
		t.Errorf("a task that has not begun: %v", err)
	} else {
		release()
	}
}

// TestFiles_WorkThatIsNowhereElseStays has a finished task whose files are away and whose
// commit is in no branch of the person: the collection leaves it, and the files come back.
func TestFiles_WorkThatIsNowhereElseStays(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	halfDone(t, wt)
	b.putAway(task, wt)
	if err := b.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusDone); err != nil {
		t.Fatal(err)
	}
	b.CollectWorktrees()
	release, err := b.UseFiles(b.task(task))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if got := readFile(filepath.Join(wt, "work.txt")); got != "more work" {
		t.Errorf("the changed file has %q", got)
	}
}

// TestFiles_GoWhenNobodyNeedsThem starts with tasks of long ago. The one that was used within
// the last days keeps its files.
func TestFiles_GoWhenNobodyNeedsThem(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	before := newBench(t, []string{repo}, nil)
	for range 3 {
		before.addWorktreeTask(store.TaskStatusWaiting)
	}
	tasks := before.store.ListTasks(t.Context(), true) // in the order in which they are looked at
	used, idle, archived := &tasks[0], &tasks[1], &tasks[2]
	if err := before.store.SetTaskArchived(t.Context(), archived.ID, true); err != nil {
		t.Fatal(err)
	}
	wt := idle.WorktreePaths[repo]
	halfDone(t, wt)
	status := git(t, wt, "status", "--porcelain")
	before.store.Close()
	lastUsed(t, before.data, used, constants.FilesStayFor-time.Hour)
	lastUsed(t, before.data, idle, constants.FilesStayFor+time.Hour)

	s, err := storetest.NewFileStore(t, before.data)
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, before.cfg)
	t.Cleanup(r.Shutdown)
	stop := start(t, r.StartPuttingFilesAway)
	testwait.Until(t, func() bool { return !exists(idle.WorktreePaths[repo]) && !exists(archived.WorktreePaths[repo]) }, "the files of the idle and of the archived task go")
	stop() // when it has looked at all
	if !exists(used.WorktreePaths[repo]) {
		t.Error("the files of the task that was used lately are gone")
	}

	release, err := r.UseFiles(idle)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if now := git(t, wt, "status", "--porcelain"); now != status || !strings.Contains(status, "?? db/") {
		t.Errorf("git says\n%s\nwant\n%s", now, status)
	}
	if changed, untracked := readFile(filepath.Join(wt, "work.txt")), readFile(filepath.Join(wt, "db", "new.sql")); changed != "more work" || untracked != "new" {
		t.Errorf("the changed file has %q, and the untracked one %q", changed, untracked)
	}
}

// TestFiles_ThatNobodyCanWriteAgainStay has idle tasks with files that git ignores: a setting
// that is only in the copy, and one that the folder has too. A person can still delete both.
func TestFiles_ThatNobodyCanWriteAgainStay(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, ".gitignore", ".env\n")
	writeFile(t, filepath.Join(repo, ".env"), "PORT=1")
	before := newBench(t, []string{repo}, nil)
	for range 2 {
		before.addWorktreeTask(store.TaskStatusWaiting)
	}
	tasks := before.store.ListTasks(t.Context(), true) // in the order in which they are looked at
	own, same := &tasks[0], &tasks[1]
	writeFile(t, filepath.Join(own.WorktreePaths[repo], ".env"), "PORT=2")
	writeFile(t, filepath.Join(same.WorktreePaths[repo], ".env"), "PORT=1")
	before.store.Close()
	for i := range tasks {
		lastUsed(t, before.data, &tasks[i], constants.FilesStayFor+time.Hour)
	}
	s, err := storetest.NewFileStore(t, before.data)
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, before.cfg)
	t.Cleanup(r.Shutdown)
	start(t, r.StartPuttingFilesAway)
	testwait.Until(t, func() bool { return !exists(same.WorktreePaths[repo]) }, "the files of the other task go")
	if got := readFile(filepath.Join(own.WorktreePaths[repo], ".env")); got != "PORT=2" {
		t.Errorf("the setting that is only in the copy is %q", got)
	}
	if err := r.PutFilesAway(t.Context(), own.ID); err != nil || exists(own.WorktreePaths[repo]) {
		t.Errorf("a person who deletes the files gets %v", err)
	}
}

// lastUsed has something happen last with a task so long ago.
func lastUsed(t *testing.T, data string, task *store.Task, ago time.Duration) {
	t.Helper()
	path := filepath.Join(data, task.ID.String(), "task.json")
	var record map[string]any
	if err := json.Unmarshal([]byte(readFile(path)), &record, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	record["updated_at"] = time.Now().Add(-ago)
	content, err := json.Marshal(record, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(content))
}

func TestFiles_WhatTheyTake(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, nil)
	big, bigAt := b.addWorktreeTask(store.TaskStatusWaiting)
	small, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(bigAt, "big"), strings.Repeat("x", 1<<20))
	elsewhere := filepath.Join(filepath.Dir(filepath.Dir(bigAt)), "11111111-1111-4111-8111-111111111111")
	writeFile(t, filepath.Join(elsewhere, "repo", "a"), "12345")
	writeFile(t, filepath.Join(filepath.Dir(elsewhere), "of-no-task", "a"), "67")
	take := func() (all map[string]runner.TaskFiles, others int64) {
		known, others, err := b.DiskUse(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		all = map[string]runner.TaskFiles{}
		for _, k := range known {
			all[k.Task.String()] = k
		}
		return all, others
	}
	all, others := take()
	before := all[big.ID.String()]
	if diff := before.Bytes - all[small.ID.String()].Bytes; len(all) != 2 || !before.Here || diff < 1<<20 || diff > 1<<20+4096 || others != 7 {
		t.Errorf("the copies take %+v, and others %d", all, others)
	}
	if err := os.Remove(filepath.Join(bigAt, "big")); err != nil {
		t.Fatal(err)
	}
	b.putAway(big, bigAt)
	b.settle()
	if all, _ = take(); all[big.ID.String()].Here || all[big.ID.String()].Bytes >= before.Bytes {
		t.Errorf("after they are put away, the copies take %+v", all)
	}
}

// TestFiles_OfAnIdleTaskWithWorkInside starts with a task of long ago that has a repository of its
// own in its copy, which git would not bring back. It keeps its files, and the next one loses them.
func TestFiles_OfAnIdleTaskWithWorkInside(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	before := newBench(t, []string{repo}, nil)
	for range 2 {
		before.addWorktreeTask(store.TaskStatusWaiting)
	}
	tasks := before.store.ListTasks(t.Context(), true) // in the order in which they are looked at
	inside := filepath.Join(tasks[0].WorktreePaths[repo], "inside")
	git(t, filepath.Dir(inside), "init", "-q", "inside")
	writeFile(t, filepath.Join(inside, "a"), "a")
	before.store.Close()
	for i := range tasks {
		lastUsed(t, before.data, &tasks[i], constants.FilesStayFor+time.Hour)
	}
	s, err := storetest.NewFileStore(t, before.data)
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, before.cfg)
	t.Cleanup(r.Shutdown)
	start(t, r.StartPuttingFilesAway)
	testwait.Until(t, func() bool { return !exists(tasks[1].WorktreePaths[repo]) }, "the files of the other task go")
	if !exists(filepath.Join(inside, "a")) {
		t.Error("the repository inside is gone")
	}
}

// TestFiles_TheBoardNamesThoseThatAreAway checks that the others still see what a task has
// changed when its files were put away.
func TestFiles_TheBoardNamesThoseThatAreAway(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	task, wt := b.addWorktreeTask(store.TaskStatusWaiting)
	halfDone(t, wt)
	b.putAway(task, wt)
	if err := b.store.UpdateTaskTitle(t.Context(), task.ID, "changed"); err != nil { // so that git is asked again
		t.Fatal(err)
	}
	files := b.onBoard(task.ID)[task.ID.String()].Files
	if want := []string{".gitignore", "db/new.sql", "work.txt"}; !slices.Equal(files, want) {
		t.Errorf("the board has %q, want %q", files, want)
	}
}
