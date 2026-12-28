// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

type recordPage struct {
	Changes []record.Change     `json:"changes"`
	Next    string              `json:"next"`
	Tasks   []shipping.TaskName `json:"tasks"`
}

func (a *api) changes(folder, only string) *httptest.ResponseRecorder {
	return a.do(http.MethodGet, "/shipping/record?"+url.Values{"folder": {folder}, "only": {only}}.Encode(), "")
}

// TestRecord_NamesTheTasksThatThePersonSees reads who accepted a change from git, and
// leads to its task for those who may open that.
func TestRecord_NamesTheTasksThatThePersonSees(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	task, err := f.s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice", OrgID: "acme"})
	must(t, err)
	git(t, f.repo, "commit", "-q", "--allow-empty", "-m", "report: months\n\nTask: "+task.ID.String()[:8]+" Months\nAccepted-by: Anna Berg")
	git(t, f.repo, "tag", "v0.1.0")
	for person, org := range map[string]string{"alice": "acme", "bob": "globex"} {
		f.signIn(t, person, org)
		page := decode[recordPage](t, f.changes(f.repo, ""))
		if len(page.Changes) != 2 || page.Changes[0].Title != "report: months" || page.Changes[0].Release != "v0.1.0" || page.Changes[0].Entries[0].By != "Anna Berg" {
			t.Errorf("%s sees %+v", person, page.Changes)
		}
		if named := len(page.Tasks) == 1 && page.Tasks[0].ID == task.ID; named != (person == "alice") || len(page.Tasks) > 1 {
			t.Errorf("%s is led to %+v", person, page.Tasks)
		}
	}
	f.signIn(t, "alice", "acme")
	if page := decode[recordPage](t, f.changes(f.repo, "unsaid")); len(page.Changes) != 1 || len(page.Changes[0].Entries) != 0 || len(page.Tasks) != 0 {
		t.Errorf("without a record are %+v", page)
	}
}

func TestRecord_WhatCannotBeAsked(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	wantReply(t, f.changes(f.repo, "mine"), http.StatusBadRequest, "record_question_invalid")
	wantReply(t, f.changes(filepath.Dir(f.repo), ""), http.StatusBadRequest, "git_folder_not_in_workspace")
	git(t, f.repo, "remote", "remove", "origin")
	git(t, f.repo, "checkout", "-q", "--orphan", "empty")
	git(t, f.repo, "branch", "-q", "-D", "main")
	if page := decode[recordPage](t, f.changes(f.repo, "")); page.Changes == nil || len(page.Changes) != 0 {
		t.Errorf("a branch without a commit has %+v", page)
	}
}

// TestCommit_NamesTheTasksThatThePersonSees reads one change with its message and its
// files, and leads to its task for those who may open that.
func TestCommit_NamesTheTasksThatThePersonSees(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	task, err := f.s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice", OrgID: "acme"})
	must(t, err)
	must(t, os.WriteFile(filepath.Join(f.repo, "months.go"), []byte("package report\n"), 0o600))
	git(t, f.repo, "add", "months.go")
	git(t, f.repo, "commit", "-q", "-m", "report: months\n\nOne page each.\n\nTask: "+task.ID.String()[:8]+" Months\nAccepted-by: Anna Berg")
	at := func(commit string) *httptest.ResponseRecorder {
		return f.do(http.MethodGet, "/shipping/commit?"+url.Values{"folder": {f.repo}, "commit": {commit}}.Encode(), "")
	}
	hash := strings.TrimSpace(git(t, f.repo, "rev-parse", "HEAD"))
	for person, org := range map[string]string{"alice": "acme", "bob": "globex"} {
		f.signIn(t, person, org)
		got := decode[struct {
			record.Whole
			Tasks []shipping.TaskName `json:"tasks"`
		}](t, at(hash))
		if got.Title != "report: months" || got.Text != "One page each." || !strings.Contains(got.Patch, "+package report") || got.Entries[0].By != "Anna Berg" {
			t.Errorf("%s sees %+v", person, got)
		}
		if named := len(got.Tasks) == 1 && got.Tasks[0].ID == task.ID; named != (person == "alice") {
			t.Errorf("%s is led to %+v", person, got.Tasks)
		}
	}
	wantReply(t, at("main"), http.StatusNotFound, "commit_not_found")
}
