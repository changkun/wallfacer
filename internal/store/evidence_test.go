// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/evidence"
)

// TestEvidence_IsCountedWhenATaskWaits has the requirements that were not checked right by the
// text that the task has now, whether an agent has shown something for them or not.
func TestEvidence_IsCountedWhenATaskWaits(t *testing.T) {
	s, ctx := newTestStore(t), t.Context()
	made, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "One", Criteria: "It is one\nIt is fast"})
	if err != nil {
		t.Fatal(err)
	}
	want := func(when string, want evidence.Count) {
		t.Helper()
		if got := mustTask(t, s, made.ID).Evidence; got != want {
			t.Errorf("%s it has %+v, want %+v", when, got, want)
		}
	}
	if err := s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusWaiting); err != nil {
		t.Fatal(err)
	}
	want("without evidence", evidence.Count{NotChecked: 2})
	if err := s.KeepEvidence(ctx, made.ID, []evidence.Entry{
		{Given: 1, Says: "It is one", By: evidence.Output, Run: "count", After: "1"}, {Given: 2, Says: "It is fast", By: evidence.Output, Run: "time count", After: "0.1s"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	want("with all of it", evidence.Count{Shown: 2})
	if err := s.TakeText(ctx, made.ID, SharedText{Prompt: "One", Criteria: "It is one\nIt is small"}, Shared{Board: "b", ID: "1"}); err != nil {
		t.Fatal(err)
	}
	want("after its team has changed a requirement", evidence.Count{Shown: 1, NotChecked: 1})
	for _, unchanged := range []bool{true, false} {
		if err := errors.Join(s.SetUnchanged(ctx, made.ID, unchanged), s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusInProgress), s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusWaiting)); err != nil {
			t.Fatal(err)
		}
		count := evidence.Count{Shown: 1}
		if !unchanged {
			count.NotChecked = 1
		}
		want(fmt.Sprintf("when that no file has changed is %v,", unchanged), count)
	}
}

// TestEvidence_IsCountedInTheLine has work that was accepted go there again after a run, where the
// landing asks for it. Work that no agent has begun with has nobody who could have checked it.
func TestEvidence_IsCountedInTheLine(t *testing.T) {
	s, ctx := newTestStore(t), t.Context()
	for from, want := range map[TaskStatus]evidence.Count{TaskStatusInProgress: {NotChecked: 1}, TaskStatusBacklog: {}} {
		made, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "One", Criteria: "It is one"})
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(s.ForceUpdateTaskStatus(ctx, made.ID, from), s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusCommitting)); err != nil {
			t.Fatal(err)
		}
		if got := mustTask(t, s, made.ID).Evidence; got != want {
			t.Errorf("after it was %s it has %+v, want %+v", from, got, want)
		}
	}
}

// TestEvidence_OfAnEarlierVersion opens a task that waits since before there was evidence.
func TestEvidence_OfAnEarlierVersion(t *testing.T) {
	dir := t.TempDir()
	id := uuid.New()
	if err := os.Mkdir(filepath.Join(dir, id.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	for criteria, want := range map[string]evidence.Count{"It is one": {NotChecked: 1}, "": {Nothing: true}} {
		content := `{"id":"` + id.String() + `","prompt":"One","criteria":"` + criteria + `","status":"waiting","last_test_result":"pass"}`
		if err := os.WriteFile(filepath.Join(dir, id.String(), "task.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := newTestFileStore(t, dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := mustTask(t, s, id).Evidence; got != want {
			t.Errorf("with the requirement %q it has %+v, want %+v", criteria, got, want)
		}
	}
}

// TestEvidencePicture_IsThereAsLongAsItsEntry has an agent show another picture than before.
func TestEvidencePicture_IsThereAsLongAsItsEntry(t *testing.T) {
	s, ctx := newTestStore(t), t.Context()
	made, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "One"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.png", "second.png"} {
		if err := s.KeepEvidence(ctx, made.ID, []evidence.Entry{{Says: "It is one", By: evidence.Picture, File: name}}, map[string][]byte{name: []byte(name)}); err != nil {
			t.Fatal(err)
		}
		if picture, err := s.EvidencePicture(made.ID, name); err != nil || string(picture) != name {
			t.Errorf("%s has %q, %v", name, picture, err)
		}
	}
	if _, err := s.EvidencePicture(made.ID, "first.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the picture of an earlier entry: %v", err)
	}
}

// TestSetQuestion_EndsWithTheAttempt has nobody asked what a new attempt may not need to know.
func TestSetQuestion_EndsWithTheAttempt(t *testing.T) {
	s, ctx := newTestStore(t), t.Context()
	made, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "Make it dark"})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(s.SetQuestion(ctx, made.ID, "How dark?"), s.ForceUpdateTaskStatus(ctx, made.ID, TaskStatusFailed)); err != nil {
		t.Fatal(err)
	}
	if got := mustTask(t, s, made.ID).Question; got != "How dark?" {
		t.Errorf("it asks %q", got)
	}
	if err := s.ResetTaskForRetry(ctx, made.ID, "Make it dark", false); err != nil {
		t.Fatal(err)
	}
	if got := mustTask(t, s, made.ID).Question; got != "" {
		t.Errorf("a new attempt asks %q", got)
	}
}
