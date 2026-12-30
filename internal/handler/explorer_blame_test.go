// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
)

func askBlame(t *testing.T, b *Board, ws, path string) *httptest.ResponseRecorder {
	t.Helper()
	return callRoute(t, b.ExplorerBlame, http.MethodGet, explorerURL("blame", ws, path), "")
}

// TestExplorerBlame names the commit of each line, and which of them are of the person.
func TestExplorerBlame(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	runGit(t, ws, "config", "user.email", "Ada@example.com")
	commit := func(content, author, date, subject string) string {
		writeTestSpec(t, ws, "src/a.txt", content)
		runGit(t, ws, "add", "-A")
		runGit(t, ws, "commit", "-q", "-m", subject, "--author", author, "--date", date)
		return gitOutput(t, ws, "rev-parse", "HEAD")
	}
	first := commit("one\ntwo\nthree\n", "Ada <ada@example.com>", "2026-12-01T10:00:00Z", "a: begin")
	second := commit("one\nTWO\nthree\n", "Bob <bob@example.com>", "2026-12-02T10:00:00Z", "a: shout")
	writeTestSpec(t, ws, "src/a.txt", "one\nTWO\nthree\nfour\n")

	b, path := newStaticWorkspaceHandler(t, []string{ws}), filepath.Join(ws, "src", "a.txt")
	rec := askBlame(t, b, ws, path)
	if strings.Contains(strings.ToLower(rec.Body.String()), "@example.com") {
		t.Errorf("the answer has the address of an author: %s", rec.Body)
	}
	want := lineHistory{
		Version: fileVersion([]byte("one\nTWO\nthree\nfour\n")),
		Commits: []lineCommit{
			{Hash: first, Author: "Ada", IsYou: true, At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Subject: "a: begin"},
			{Hash: second, Author: "Bob", At: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Subject: "a: shout"},
		},
		Lines: []lineRange{{From: 1, To: 1}, {From: 2, To: 2, Commit: 1}, {From: 3, To: 3}, {From: 4, To: 4, Commit: -1}},
	}
	if got := decodeResponse[lineHistory](t, rec); !reflect.DeepEqual(got, want) {
		t.Errorf("the history is %+v, want %+v", got, want)
	}
	read := callRoute(t, b.ExplorerReadFile, http.MethodGet, explorerURL("file", ws, path), "")
	if got := read.Header().Get("ETag"); got != want.Version {
		t.Errorf("the file has the version %s, and its history %s", got, want.Version)
	}
}

// TestExplorerBlame_WithoutAHistory answers with no lines wherever git has nothing to say.
func TestExplorerBlame_WithoutAHistory(t *testing.T) {
	t.Parallel()
	repo, plain := initGitTestRepo(t), t.TempDir()
	writeTestSpec(t, repo, ".gitignore", "ignored.txt\n")
	for _, name := range []string{"ignored.txt", "new.txt"} {
		writeTestSpec(t, repo, name, "x\n")
	}
	writeTestSpec(t, plain, "a.txt", "x\n")
	b := newStaticWorkspaceHandler(t, []string{repo, plain})
	kept := b.pages().Dir()
	runGit(t, repo, "init", "-q", kept) // as in a home folder that is a repository
	writeTestSpec(t, kept, "deck.html", "x\n")
	runGit(t, kept, "add", "-A")
	runGit(t, kept, "-c", "user.name=Ada", "-c", "user.email=ada@example.com", "commit", "-q", "-m", "pages")

	for what, file := range map[string][2]string{
		"ignored": {repo, "ignored.txt"}, "not tracked": {repo, "new.txt"}, "of git": {repo, ".git/HEAD"},
		"outside a repository": {plain, "a.txt"}, "a page": {kept, "deck.html"},
	} {
		t.Run(what, func(t *testing.T) {
			rec := askBlame(t, b, file[0], filepath.Join(file[0], filepath.FromSlash(file[1])))
			wantResponse(t, rec, http.StatusOK, `"commits":[],"lines":[]`)
		})
	}
}

// TestExplorerBlame_RefusedPaths refuses what cannot be read either.
func TestExplorerBlame_RefusedPaths(t *testing.T) {
	t.Parallel()
	ws, outside := initGitTestRepo(t), initGitTestRepo(t)
	writeTestSpec(t, outside, "a.txt", "secret\n")
	if err := os.WriteFile(filepath.Join(ws, "large.txt"), bytes.Repeat([]byte("x\n"), int(constants.ExplorerMaxFileSize)), 0o600); err != nil {
		t.Fatal(err)
	}
	b := newStaticWorkspaceHandler(t, []string{ws})
	link := filepath.Join(ws, "link.txt")
	if err := os.Symlink(filepath.Join(outside, "a.txt"), link); err == nil {
		wantResponse(t, askBlame(t, b, ws, link), http.StatusBadRequest, "file_outside_workspace")
	}
	wantResponse(t, askBlame(t, b, ws, filepath.Join(outside, "a.txt")), http.StatusBadRequest, "file_outside_workspace")
	wantResponse(t, askBlame(t, b, outside, filepath.Join(outside, "a.txt")), http.StatusBadRequest, "")
	wantResponse(t, askBlame(t, b, ws, filepath.Join(ws, "none.txt")), http.StatusNotFound, "file_not_found")
	wantResponse(t, askBlame(t, b, ws, ws), http.StatusBadRequest, "file_is_folder")
	wantResponse(t, askBlame(t, b, ws, filepath.Join(ws, "large.txt")), http.StatusRequestEntityTooLarge, "file_too_large")
}
