// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// The issue of a task is closed once for each landing.
func TestIssueOutcome(t *testing.T) {
	s := newTestStore(t)
	about := About{Kind: AboutIssue, Tracker: TrackerLinear, Source: "ENG", ID: "ENG-7", Closes: true}
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "x", About: &about})
	if err != nil {
		t.Fatal(err)
	}
	stands := func(open bool, problem string) {
		t.Helper()
		got, err := s.GetTask(bg(), task.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.LeavesIssueOpen() != open {
			t.Errorf("the issue is left open: %v, want %v", got.LeavesIssueOpen(), open)
		}
		if (got.IssueOutcome == nil) != (problem == "") || got.IssueOutcome != nil && got.IssueOutcome.Problem != problem {
			t.Errorf("the outcome is %+v, want %q", got.IssueOutcome, problem)
		}
	}
	settle := func(landings int, problem string) {
		t.Helper()
		if err := s.SetIssueOutcome(bg(), task.ID, landings, IssueOutcome{At: time.Now(), Problem: problem}); err != nil {
			t.Fatal(err)
		}
	}
	land := func(commit string) {
		t.Helper()
		if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusCommitting); err != nil {
			t.Fatal(err)
		}
		if err := s.LandedIn(bg(), task.ID, "/repo", LandedCommits{Tip: commit}); err != nil {
			t.Fatal(err)
		}
		stands(false, "")
		if err := s.Landed(bg(), task.ID, Following{}); err != nil {
			t.Fatal(err)
		}
	}
	settle(0, "too early")
	stands(false, "")

	land("c1")
	stands(true, "")
	settle(1, "first")
	stands(false, "first")
	settle(1, "again")
	stands(false, "first")

	if err := s.ForceUpdateTaskStatus(bg(), task.ID, TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	stands(false, "")
	settle(1, "about the work before")
	stands(false, "")
	land("c2")
	settle(1, "about the work before")
	stands(true, "")
	settle(2, "second")
	stands(false, "second")

	if err := s.SetIssueOutcome(bg(), uuid.New(), 1, IssueOutcome{}); err == nil {
		t.Error("a task that is not there has an outcome")
	}
}
