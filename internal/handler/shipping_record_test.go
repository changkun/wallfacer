// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"fmt"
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
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// changes asks for the changes of the repository, with these names and values.
func (f *shippingFixture) changes(ask ...string) *httptest.ResponseRecorder {
	of := url.Values{"folder": {f.repo}}
	for i := 0; i < len(ask); i += 2 {
		of.Set(ask[i], ask[i+1])
	}
	return f.do(http.MethodGet, "/shipping/changes?"+of.Encode(), "")
}

// TestShippingChanges_HaveTheirRecord reads from git who accepted a change, and what has no
// record. It has one name on the page and in each list: that of its task.
func TestShippingChanges_HaveTheirRecord(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	git(t, f.repo, "tag", "v0.0.1")
	git(t, f.repo, "commit", "-q", "--allow-empty", "-m", "report: months\n\nTask: 5b1c9a52 A page for each month\nAccepted-by: Anna Berg")
	git(t, f.repo, "commit", "-q", "--allow-empty", "-m", "by hand")
	waiting := decode[shipping.MoreChanges](t, f.changes()).Changes
	page := f.only(t).Waiting
	for _, seen := range [][]shipping.Change{waiting, page} {
		if len(seen) != 2 || seen[1].Title != "A page for each month" || seen[1].Entries[0].By != "Anna Berg" || len(seen[0].Entries) != 0 {
			t.Errorf("not released is %+v", seen)
		}
	}
	if unsaid := decode[shipping.MoreChanges](t, f.changes("only", "unsaid")).Changes; len(unsaid) != 1 || unsaid[0].Title != "by hand" {
		t.Errorf("without a record are %+v", unsaid)
	}
	git(t, f.repo, "tag", "v0.1.0")
	if r := f.only(t); r.Releases[0].Tasks != 1 {
		t.Errorf("v0.1.0 has the work of %d tasks", r.Releases[0].Tasks)
	}
	if untested := decode[shipping.MoreChanges](t, f.changes("release", "v0.1.0", "only", "untested")).Changes; len(untested) != 1 || untested[0].Title != "A page for each month" {
		t.Errorf("not tested are %+v", untested)
	}
}

// The page has the newest releases, and the ones before them are asked for.
func TestShippingReleases_ThatThePageHasNoRoomFor(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	for n := range 14 {
		git(t, f.repo, "commit", "-q", "--allow-empty", "-m", "report: months\n\nTask: 5b1c9a52 A page for each month")
		git(t, f.repo, "tag", fmt.Sprintf("v0.%d.0", n))
	}
	r := f.only(t)
	if len(r.Releases) != 12 || r.ReleasesTotal != 14 || r.Releases[11].Tag != "v0.2.0" {
		t.Fatalf("the page has %d of %d releases", len(r.Releases), r.ReleasesTotal)
	}
	ask := func(folder, before string) *httptest.ResponseRecorder {
		return f.do(http.MethodGet, "/shipping/releases?"+url.Values{"folder": {folder}, "before": {before}}.Encode(), "")
	}
	older := decode[shipping.MoreReleases](t, ask(f.repo, "v0.2.0")).Releases
	if len(older) != 2 || older[0].Tag != "v0.1.0" || older[0].Tasks != 1 || older[1].Commits != 2 {
		t.Errorf("before v0.2.0 came %+v", older)
	}
	if first := decode[shipping.MoreReleases](t, ask(f.repo, "v0.0.0")).Releases; first == nil || len(first) != 0 {
		t.Errorf("before the first release came %+v", first)
	}
	wantReply(t, ask(f.repo, "v9.0.0"), http.StatusNotFound, "release_not_found")
	wantReply(t, ask(filepath.Dir(f.repo), "v0.2.0"), http.StatusBadRequest, "git_folder_not_in_workspace")
}

func TestShippingChanges_WhatCannotBeAsked(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	wantReply(t, f.changes("only", "mine"), http.StatusBadRequest, "shipping_changes_question_invalid")
	wantReply(t, f.changes("folder", filepath.Dir(f.repo)), http.StatusBadRequest, "git_folder_not_in_workspace")
	git(t, f.repo, "remote", "remove", "origin")
	git(t, f.repo, "checkout", "-q", "--orphan", "empty")
	git(t, f.repo, "branch", "-q", "-D", "main")
	if none := decode[shipping.MoreChanges](t, f.changes()); none.Changes == nil || len(none.Changes) != 0 {
		t.Errorf("a branch without a commit has %+v", none)
	}
}

// A merge that git named has the checks, and what it brought can be released with it.
func TestShippingPage_AMergeWithoutAName(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	setIdentity(t, f.repo)
	git(t, f.repo, "tag", "v0.1.0")
	git(t, f.repo, "checkout", "-q", "-b", "side")
	git(t, f.repo, "commit", "-q", "--allow-empty", "-m", "feat: a page")
	git(t, f.repo, "checkout", "-q", "main")
	git(t, f.repo, "merge", "-q", "--no-ff", "--no-edit", "side")
	git(t, f.repo, "push", "-q", "origin", "main")
	merge := testrepo.Tip(t, f.repo, "main")
	r := f.only(t)
	if len(r.Waiting) != 1 || r.Waiting[0].Title != "A page" || r.Waiting[0].CameWith != merge || r.Releasable != merge {
		t.Errorf("waiting is %+v, and %q can be released, want %s", r.Waiting, r.Releasable, merge)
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
	hash := strings.TrimSpace(testrepo.Tip(t, f.repo, "HEAD"))
	for person, is := range map[string]struct{ org, title string }{"alice": {"acme", task.Label()}, "bob": {"globex", "Months"}} {
		f.signIn(t, person, is.org)
		got := decode[struct {
			record.Whole
			Tasks []shipping.TaskName `json:"tasks"`
		}](t, at(hash))
		if got.Title != is.title || got.Text != "One page each." || !strings.Contains(got.Patch, "+package report") || got.Entries[0].By != "Anna Berg" {
			t.Errorf("%s sees %+v", person, got)
		}
		if named := len(got.Tasks) == 1 && got.Tasks[0].ID == task.ID; named != (person == "alice") {
			t.Errorf("%s is led to %+v", person, got.Tasks)
		}
	}
	wantReply(t, at("main"), http.StatusNotFound, "commit_not_found")
}

// The page of a commit is called what the list calls it that led there, and not by the subject
// with the word for its kind.
func TestCommit_HasTheNameOfTheList(t *testing.T) {
	t.Parallel()
	f := newShippingFixture(t, byTag)
	for subject, name := range map[string]string{"fix(cli): count the empty lines": "Count the empty lines", "report: months": "report: months"} {
		git(t, f.repo, "commit", "-q", "--allow-empty", "-m", subject)
		hash := testrepo.Tip(t, f.repo, "HEAD")
		listed := decode[shipping.MoreChanges](t, f.changes()).Changes[0]
		page := decode[record.Whole](t, f.do(http.MethodGet, "/shipping/commit?"+url.Values{"folder": {f.repo}, "commit": {hash}}.Encode(), ""))
		if listed.Title != name || page.Title != name {
			t.Errorf("%q is %q in the list and %q on its page, want %q", subject, listed.Title, page.Title, name)
		}
	}
}
