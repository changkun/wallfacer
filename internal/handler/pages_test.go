// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// listPages returns what the list of the pages says, by the path of each file on the disk.
func listPages(t *testing.T, b *Board) (paths []string, of map[string]pageFile) {
	t.Helper()
	list := decodeResponse[pageList](t, callRoute(t, b.ListPages, http.MethodGet, "/", ""))
	of = map[string]pageFile{}
	for _, p := range list.Pages {
		at := filepath.Join(p.Folder, filepath.FromSlash(p.Path))
		paths, of[at] = append(paths, at), p
	}
	return paths, of
}

// openPage asks for a file at an address of a list, or beside it, as a browser does.
func openPage(t *testing.T, b *Board, address string) *httptest.ResponseRecorder {
	t.Helper()
	ticket, path, _ := strings.Cut(strings.TrimPrefix(address, "/page/"), "/")
	path, err := url.PathUnescape(path)
	if err != nil {
		t.Fatal(err)
	}
	return callRoute(t, b.api.ServePage, http.MethodGet, "/", "", "ticket", ticket, "path", path)
}

// TestPages_OfAWorkspace lists the pages that Wallfacer keeps, whatever the folders of its
// repositories are called, and opens them.
func TestPages_OfAWorkspace(t *testing.T) {
	t.Parallel()
	app := t.TempDir()
	b := newStaticWorkspaceHandler(t, []string{app})
	if paths, _ := listPages(t, b); len(paths) != 0 {
		t.Errorf("a new workspace has the pages %v", paths)
	}
	kept := b.Pages().Dir()
	files := []string{filepath.Join(kept, "month", "index.html"), filepath.Join(kept, "month", "clock.svg"), filepath.Join(kept, "Release plan.html")}
	writeExplorerFile(t, app, "artifacts/manual.html", "is a file like any other")
	for i, at := range files {
		writeExplorerFile(t, filepath.Dir(at), filepath.Base(at), "this is "+filepath.Base(at))
		changed := time.Now().Add(time.Duration(i-len(files)) * time.Minute)
		if err := os.Chtimes(at, changed, changed); err != nil {
			t.Fatal(err)
		}
	}

	paths, of := listPages(t, b)
	slices.Reverse(paths)
	if !slices.Equal(paths, files) {
		t.Fatalf("listed from the last on %v, want %v", paths, files)
	}
	for _, at := range files {
		if got := of[at]; got.Part != strings.HasSuffix(at, ".svg") {
			t.Errorf("%s is a part of a page: %v", at, got.Part)
		}
		wantResponse(t, openPage(t, b, of[at].URL), http.StatusOK, "this is "+filepath.Base(at))
	}
	if state := decodeResponse[core.WorkspaceState](t, callRoute(t, b.GetWorkspace, http.MethodGet, "/", "")); state.Pages != of[files[2]].Folder {
		t.Errorf("the workspace says that its pages are in %q, and the list %q", state.Pages, of[files[2]].Folder)
	}
}

// TestExplorerPage gives an address to a web page wherever it is in a repository, which opens the
// folder that it is in and nothing around it.
func TestExplorerPage(t *testing.T) {
	t.Parallel()
	app := t.TempDir()
	b := newStaticWorkspaceHandler(t, []string{app})
	for path, text := range map[string]string{
		"docs/Release notes/index.html": "the notes", "docs/Release notes/style.css": "a style", "docs/Release notes/.settings.json": "a password",
		"docs/plan.json": "the plan", "main.go": "a program", ".hidden.html": "",
	} {
		writeExplorerFile(t, app, path, text)
	}
	ask := func(path string) *httptest.ResponseRecorder {
		return callRoute(t, b.ExplorerPage, http.MethodGet, "/?"+url.Values{"workspace": {app}, "path": {filepath.Join(app, path)}}.Encode(), "")
	}
	got := decodeResponse[pageFile](t, ask("docs/Release notes/index.html"))
	if got.Folder != app || got.Path != "docs/Release notes/index.html" || got.Size != int64(len("the notes")) || got.Modified.IsZero() {
		t.Errorf("the page is %+v", got)
	}
	wantResponse(t, openPage(t, b, got.URL), http.StatusOK, "the notes")
	beside := strings.TrimSuffix(got.URL, "index.html")
	wantResponse(t, openPage(t, b, beside+"style.css"), http.StatusOK, "a style")
	for _, path := range []string{"../plan.json", "docs/plan.json", ".settings.json"} {
		wantResponse(t, openPage(t, b, beside+path), http.StatusNotFound, "")
	}
	for path, code := range map[string]string{"main.go": "file_no_web_page", ".hidden.html": "file_no_web_page", "../beside.html": "file_outside_workspace"} {
		wantResponse(t, ask(path), http.StatusBadRequest, code)
	}
	wantResponse(t, ask("gone.html"), http.StatusNotFound, "file_not_found")
}

// TestPages_ThatCannotBeRead says so, and does not show a workspace without pages.
func TestPages_ThatCannotBeRead(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Windows says of a folder in a file that it is missing")
	}
	b := newStaticWorkspaceHandler(t, []string{t.TempDir()})
	writeExplorerFile(t, b.Workspaces.DataDir, workspacetest.DataKey, "a file where the data are")
	wantResponse(t, callRoute(t, b.ListPages, http.MethodGet, "/", ""), http.StatusInternalServerError, "pages_unreadable")
}

// TestServePage_AsAPageWithoutRights holds what goes with every file of a page.
func TestServePage_AsAPageWithoutRights(t *testing.T) {
	t.Parallel()
	b := newStaticWorkspaceHandler(t, []string{t.TempDir()})
	writeExplorerFile(t, b.Pages().Dir(), "deck.html", "<h1>slides</h1>")
	_, of := listPages(t, b)
	rec := openPage(t, b, of[filepath.Join(b.Pages().Dir(), "deck.html")].URL)
	wantResponse(t, rec, http.StatusOK, "slides")
	for name, want := range map[string]string{
		"Content-Type":                "text/html; charset=utf-8",
		"Cache-Control":               "no-store",
		"X-Content-Type-Options":      "nosniff",
		"Referrer-Policy":             "no-referrer",
		"Access-Control-Allow-Origin": "*",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	policy := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(policy, "sandbox allow-scripts") || strings.Contains(policy, "allow-same-origin") {
		t.Errorf("policy = %q, want a sandbox without the origin of the console", policy)
	}
}

// TestServePage_OnlyWhatAPageIsMadeOf serves the files beside a page, and nothing else.
func TestServePage_OnlyWhatAPageIsMadeOf(t *testing.T) {
	t.Parallel()
	b := newStaticWorkspaceHandler(t, []string{t.TempDir()})
	dir := b.Pages().Dir()
	for path, text := range map[string]string{
		"month/index.html": "", "month/style.css": "a style", "month/main.go": "a program", "month.html/a.html": "", "../beside.html": "outside",
	} {
		writeExplorerFile(t, dir, path, text)
	}
	_, of := listPages(t, b)
	beside := strings.TrimSuffix(of[filepath.Join(dir, "month", "index.html")].URL, "month/index.html")
	wantResponse(t, openPage(t, b, beside+"month/style.css"), http.StatusOK, "a style")
	for _, path := range []string{"", "month", "month.html", "month/main.go", "gone.html", "../beside.html", "..%2Fbeside.html"} {
		if rec := openPage(t, b, beside+path); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "outside") {
			t.Errorf("%q = %d %q, want 404", path, rec.Code, rec.Body.String())
		}
	}
	wantResponse(t, openPage(t, b, "/page/invented/month/style.css"), http.StatusNotFound, "not valid any more")
}

// TestDeletePage deletes a page that Wallfacer keeps, and none of a repository.
func TestDeletePage(t *testing.T) {
	t.Parallel()
	app := t.TempDir()
	b := newStaticWorkspaceHandler(t, []string{app})
	writeExplorerFile(t, b.Pages().Dir(), "Release plan.html", "")
	writeExplorerFile(t, app, "artifacts/deck.html", "")
	remove := func(path string) *httptest.ResponseRecorder {
		return callRoute(t, b.DeletePage, http.MethodDelete, "/?path="+url.QueryEscape(path), "")
	}
	for _, path := range []string{"", "deck.html", "artifacts/deck.html", "../pages/Release plan.html"} {
		wantResponse(t, remove(path), http.StatusNotFound, "page_not_found")
	}
	wantResponse(t, remove("Release plan.html"), http.StatusNoContent, "")
	if paths, _ := listPages(t, b); len(paths) != 0 {
		t.Errorf("%v are left", paths)
	}
	if _, err := os.Stat(filepath.Join(app, "artifacts", "deck.html")); err != nil {
		t.Errorf("the file of the repository: %v", err)
	}
}

// TestExplorer_OpensPages reads and saves the source of a page that Wallfacer keeps like that
// of any file. No commit is made, although the data can lie in a repository, as in the home
// folder of a person who keeps their settings in one.
func TestExplorer_OpensPages(t *testing.T) {
	t.Parallel()
	b := newStaticWorkspaceHandler(t, []string{t.TempDir()})
	home := filepath.Dir(b.Pages().Dir())
	writeExplorerFile(t, b.Pages().Dir(), "plan.html", "<h1>Plan</h1>")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "Ada"}, {"config", "user.email", "ada@example.com"}, {"add", "-A"}, {"commit", "-q", "-m", "first"}} {
		gitRun(t, home, args...)
	}
	at := filepath.Join(b.Pages().Dir(), "plan.html")
	query := "/?" + url.Values{"workspace": {b.Pages().Dir()}, "path": {at}}.Encode()
	wantResponse(t, callRoute(t, b.ExplorerReadFile, http.MethodGet, query, ""), http.StatusOK, "<h1>Plan</h1>")
	body, err := json.Marshal(writeFileRequest{Path: at, Workspace: b.Pages().Dir(), Content: "<h1>New plan</h1>"}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	wantResponse(t, callRoute(t, b.ExplorerWriteFile, http.MethodPut, "/", string(body)), http.StatusOK, "ok")
	if now, err := os.ReadFile(at); err != nil || string(now) != "<h1>New plan</h1>" {
		t.Errorf("the page is %q, %v", now, err)
	}
	if subjects := gitLogSubjects(t, home); len(subjects) != 1 {
		t.Errorf("the repository around the data has the commits %q, want only the first", subjects)
	}
	if watched := b.ValidatedExpandedDirs(b.Pages().Dir()); len(watched) != 1 {
		t.Errorf("%v are watched for changes, want the folder of the pages", watched)
	}
}

// TestPageTickets holds what a ticket opens and for how long, and that the
// addresses in a list stay the same while a ticket is young.
func TestPageTickets(t *testing.T) {
	t.Parallel()
	var tickets pageTickets
	start := time.Now()
	first := tickets.issue("/w/a/docs", start)
	if again := tickets.issue("/w/a/docs", start.Add(pageTicketLife/2-time.Second)); again != first {
		t.Error("a young ticket was replaced")
	}
	if other := tickets.issue("/w/b/docs", start); other == first {
		t.Error("two folders share a ticket")
	}
	next := tickets.issue("/w/a/docs", start.Add(pageTicketLife/2))
	if next == first {
		t.Error("an old ticket was given out again")
	}
	for _, tt := range []struct {
		name, ticket string
		at           time.Duration
		want         string
	}{
		{"the first one, just before its end", first, pageTicketLife - time.Second, "/w/a/docs"},
		{"the first one, at its end", first, pageTicketLife, ""},
		{"the next one, at the same time", next, pageTicketLife, "/w/a/docs"},
		{"an invented one", "deck.html", 0, ""},
		{"none", "", 0, ""},
	} {
		if got := tickets.folder(tt.ticket, start.Add(tt.at)); got != tt.want {
			t.Errorf("%s reads %q, want %q", tt.name, got, tt.want)
		}
	}
	tickets.issue("/w/c/docs", start.Add(2*pageTicketLife))
	if len(tickets.open) != 1 {
		t.Errorf("%d tickets are kept, want only the one that is valid", len(tickets.open))
	}
}
