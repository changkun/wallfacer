// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

// given are files that wait in the workspace of the store.
func given(t *testing.T, dir string, names ...string) []attachment.Source {
	t.Helper()
	w := attachment.WaitingIn(dir)
	var out []attachment.Source
	for _, name := range names {
		file, err := w.Keep(name, strings.NewReader("content of "+name))
		if err != nil {
			t.Fatal(err)
		}
		source, err := w.Find(file.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, source)
	}
	return out
}

func inFolder(t *testing.T, s *store.Store, task *store.Task) []string {
	t.Helper()
	entries, err := os.ReadDir(string(s.FilesOf(task.ID)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func wantFiles(t *testing.T, s *store.Store, task *store.Task, want ...string) {
	t.Helper()
	now, err := s.GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range now.Files {
		got = append(got, f.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the task has %v, want %v", got, want)
	}
	slices.Sort(want)
	if got := inFolder(t, s, task); !slices.Equal(got, want) {
		t.Errorf("its folder has %v, want %v", got, want)
	}
}

func TestCreateTasks_EachHasTheFiles(t *testing.T) {
	s, dir := openStore(t)
	files := given(t, dir, "a.png", "b.txt")
	tasks, err := s.CreateTasks(t.Context(), []store.TaskCreateOptions{{Prompt: "one", Files: files}, {Prompt: "two", Files: files}})
	if err != nil {
		t.Fatal(err)
	}
	wantFiles(t, s, &tasks[0], "a.png", "b.txt")
	wantFiles(t, s, &tasks[1], "a.png", "b.txt")
}

func TestCreateTasks_NoneWhenAFileIsMissing(t *testing.T) {
	s, dir := openStore(t)
	files := given(t, dir, "a.png", "b.txt")
	if err := os.RemoveAll(filepath.Join(dir, "files", files[1].ID.String())); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTasks(t.Context(), []store.TaskCreateOptions{{Prompt: "one"}, {Prompt: "two", Files: files}}); err == nil {
		t.Fatal("the tasks were created")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*", "task.json")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 { // the files that wait
		t.Errorf("left behind: %v", entries)
	}
}

func TestEditTask_ChangesTheFiles(t *testing.T) {
	s, dir := openStore(t)
	files := given(t, dir, "a.png", "b.txt", "a.png")
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Files: files[:2]})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(files ...attachment.Source) error {
		return s.EditTask(t.Context(), task.ID, store.TaskEdit{Files: &files})
	}
	if err := edit(files[2], files[0]); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, s, task, "a-2.png", "a.png")
	if err := edit(); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, s, task)

	if err := s.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := edit(files[1]); !errors.Is(err, store.ErrEditTask) {
		t.Errorf("while the agent works: %v", err)
	}
	wantFiles(t, s, task)
}

func TestPost_TheMessageHasItsFiles(t *testing.T) {
	s, dir := openStore(t)
	files := given(t, dir, "a.png")
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Files: files})
	if err != nil {
		t.Fatal(err)
	}
	say := func() (store.Posted, error) {
		return s.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "see"}, files...)
	}
	posted, err := say()
	if err != nil {
		t.Fatal(err)
	}
	now, err := s.GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := now.Inbox[0].Files; len(got) != 1 || got[0].Name != "a-2.png" || got[0].ID != files[0].ID {
		t.Errorf("the message has %+v", got)
	}

	if _, err := s.TakeBack(t.Context(), task.ID, posted.Message.ID); err != nil {
		t.Fatal(err)
	}
	wantFiles(t, s, task, "a.png")
	if err := s.CancelTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := say(); !errors.Is(err, store.ErrTaskClosed) {
		t.Errorf("to a task that is over: %v", err)
	}
	wantFiles(t, s, task, "a.png")
}

func TestPost_ToNoTaskMakesNoFolder(t *testing.T) {
	s, dir := openStore(t)
	other := store.Task{}
	_, err := s.Post(context.Background(), other.ID, store.Message{}, given(t, dir, "a.png")...)
	if !errors.Is(err, store.ErrTaskNotFound) {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, other.ID.String())); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("there is a folder for it: %v", err)
	}
}
