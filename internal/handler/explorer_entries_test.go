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

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv"
)

// entries asks for changes of the files in one folder of a workspace.
type entries struct {
	t    *testing.T
	b    *Board
	root string
}

func (e entries) ask(fn http.HandlerFunc, method, target string, body map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		e.t.Fatal(err)
	}
	return callRoute(e.t, fn, method, target, string(raw))
}

// make asks for a new file or folder in a folder, which is given from the root on.
func (e entries) make(kind, folder, name string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.ask(e.b.ExplorerCreate, http.MethodPost, "/", map[string]string{
		"workspace": e.root, "folder": filepath.Join(e.root, folder), "name": name, "type": kind,
	})
}

func (e entries) rename(path, name string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.ask(e.b.ExplorerRename, http.MethodPatch, "/", map[string]string{
		"workspace": e.root, "path": filepath.Join(e.root, path), "name": name,
	})
}

func (e entries) delete(path string, contents ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	query := url.Values{"workspace": {e.root}, "path": {filepath.Join(e.root, path)}, "contents": contents}
	return e.ask(e.b.ExplorerDelete, http.MethodDelete, "/?"+query.Encode(), nil)
}

// has returns what is in a folder of the root, by name.
func (e entries) has(folder string) []string {
	e.t.Helper()
	list, err := os.ReadDir(filepath.Join(e.root, folder))
	if err != nil {
		e.t.Fatal(err)
	}
	names := []string{}
	for _, entry := range list {
		names = append(names, entry.Name())
	}
	return names
}

func (e entries) wantHas(folder string, want ...string) {
	e.t.Helper()
	if got := e.has(folder); !slices.Equal(got, want) {
		e.t.Errorf("%q has %q, want %q", folder, got, want)
	}
}

func newEntries(t *testing.T) entries {
	t.Helper()
	root := t.TempDir()
	return entries{t: t, b: newStaticWorkspaceHandler(t, []string{root}), root: root}
}

func link(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skipf("no links here: %v", err)
	}
}

// TestEntries_UnusualNames makes, renames and deletes files whose names a shell, an address or a
// pattern would read as something else.
func TestEntries_UnusualNames(t *testing.T) {
	t.Parallel()
	e := newEntries(t)
	names := []string{"a file.txt", "日本語 ✓.md", "it's 100% #1 & co", ".hidden", "-rf", "[a-z]", "$HOME"}
	if runtime.GOOS != "windows" {
		names = append(names, `"quoted"?*`, "a:b", "...")
	}
	for _, name := range names {
		wantResponse(t, e.make("file", "", name), http.StatusNoContent, "")
		e.wantHas("", name)
		wantResponse(t, e.rename(name, name+" 2"), http.StatusNoContent, "")
		e.wantHas("", name+" 2")
		wantResponse(t, e.delete(name+" 2"), http.StatusNoContent, "")
		e.wantHas("")
	}
	wantResponse(t, e.make("dir", "", "Neue Mappe"), http.StatusNoContent, "")
	wantResponse(t, e.make("file", "Neue Mappe", "ä.txt"), http.StatusNoContent, "")
	wantResponse(t, e.rename("Neue Mappe", "Ordner"), http.StatusNoContent, "")
	e.wantHas("Ordner", "ä.txt")
}

// TestEntries_RefusedNames refuses names that are no names, and makes nothing.
func TestEntries_RefusedNames(t *testing.T) {
	t.Parallel()
	e := newEntries(t)
	writeTestSpec(t, e.root, "a.txt", "text")
	writeTestSpec(t, e.root, "sub/b.txt", "text")
	for _, name := range []string{".", "..", "../b", "sub/new", `sub\new`, "/tmp/x", "a\nb", "a\x00b", strings.Repeat("n", 300)} {
		wantResponse(t, e.make("file", "", name), http.StatusUnprocessableEntity, "file_name_invalid")
		wantResponse(t, e.make("dir", "", name), http.StatusUnprocessableEntity, "file_name_invalid")
		wantResponse(t, e.rename("a.txt", name), http.StatusUnprocessableEntity, "file_name_invalid")
	}
	wantResponse(t, e.make("file", "", ""), http.StatusBadRequest, "file_path_missing")
	wantResponse(t, e.rename("a.txt", ""), http.StatusBadRequest, "file_path_missing")
	e.wantHas("", "a.txt", "sub")
	e.wantHas("sub", "b.txt")
}

// TestEntries_NameIsTaken replaces nothing: neither by a new file, nor by one that is renamed.
func TestEntries_NameIsTaken(t *testing.T) {
	t.Parallel()
	e := newEntries(t)
	writeTestSpec(t, e.root, "a.txt", "a")
	writeTestSpec(t, e.root, "b.txt", "b")
	writeTestSpec(t, e.root, "full/c.txt", "c")
	if err := os.Mkdir(filepath.Join(e.root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, taken := range []string{"b.txt", "full", "empty"} {
		wantResponse(t, e.make("file", "", taken), http.StatusConflict, "file_exists")
		wantResponse(t, e.make("dir", "", taken), http.StatusConflict, "file_exists")
		wantResponse(t, e.rename("a.txt", taken), http.StatusConflict, "file_exists")
	}
	wantResponse(t, e.rename("full", "empty"), http.StatusConflict, "file_exists")
	// Two names of one file are two files to whoever sees them in the list.
	if err := os.Link(filepath.Join(e.root, "a.txt"), filepath.Join(e.root, "same.txt")); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, e.rename("a.txt", "same.txt"), http.StatusConflict, "file_exists")
	e.wantHas("", "a.txt", "b.txt", "empty", "full", "same.txt")
	if got := readTestFile(t, e.root, "b.txt"); got != "b" {
		t.Errorf("b.txt = %q, want it as before", got)
	}
	wantResponse(t, e.rename("a.txt", "A.txt"), http.StatusNoContent, "")
	if got := e.has(""); !slices.Contains(got, "A.txt") || slices.Contains(got, "a.txt") {
		t.Errorf("the folder has %q, want A.txt for a.txt", got)
	}
}

// TestEntries_Links changes nothing outside of the workspace, whatever a link in it leads to.
func TestEntries_Links(t *testing.T) {
	t.Parallel()
	e, outside := newEntries(t), t.TempDir()
	writeTestSpec(t, outside, "theirs.txt", "keep")
	link(t, outside, filepath.Join(e.root, "out"))
	link(t, filepath.Join(outside, "theirs.txt"), filepath.Join(e.root, "out.txt"))

	wantResponse(t, e.make("file", "out", "new.txt"), http.StatusBadRequest, "file_outside_workspace")
	wantResponse(t, e.rename("out/theirs.txt", "mine.txt"), http.StatusBadRequest, "file_outside_workspace")
	wantResponse(t, e.delete("out/theirs.txt"), http.StatusBadRequest, "file_outside_workspace")
	wantResponse(t, e.delete("../"+filepath.Base(outside), "true"), http.StatusBadRequest, "file_outside_workspace")

	// The link itself is an entry of the workspace.
	wantResponse(t, e.rename("out", "away"), http.StatusNoContent, "")
	wantResponse(t, e.delete("away", "true"), http.StatusNoContent, "")
	wantResponse(t, e.delete("out.txt"), http.StatusNoContent, "")
	e.wantHas("")
	if got := readTestFile(t, outside, "theirs.txt"); got != "keep" {
		t.Errorf("the file outside = %q, want it as before", got)
	}

	// One that stays inside is a way like any other.
	writeTestSpec(t, e.root, "docs/a.txt", "a")
	link(t, filepath.Join(e.root, "docs"), filepath.Join(e.root, "pages"))
	wantResponse(t, e.rename("pages/a.txt", "b.txt"), http.StatusNoContent, "")
	wantResponse(t, e.delete("pages", "true"), http.StatusNoContent, "")
	e.wantHas("docs", "b.txt")
	// What a folder has is deleted with it, and not what its links lead to.
	link(t, outside, filepath.Join(e.root, "docs", "out"))
	wantResponse(t, e.delete("docs", "true"), http.StatusNoContent, "")
	if got := readTestFile(t, outside, "theirs.txt"); got != "keep" {
		t.Errorf("the file outside = %q, want it as before", got)
	}
}

// TestEntries_FolderThatIsNotEmpty goes only when the person knows that there is something in it.
func TestEntries_FolderThatIsNotEmpty(t *testing.T) {
	t.Parallel()
	e := newEntries(t)
	writeTestSpec(t, e.root, "docs/deep/a.txt", "a")
	wantResponse(t, e.delete("docs"), http.StatusConflict, "folder_not_empty")
	wantResponse(t, e.delete("docs", "false"), http.StatusConflict, "folder_not_empty")
	e.wantHas("docs/deep", "a.txt")
	wantResponse(t, e.delete("docs", "true"), http.StatusNoContent, "")
	wantResponse(t, e.delete("docs", "true"), http.StatusNotFound, "file_not_found")
	wantResponse(t, e.rename("docs", "pages"), http.StatusNotFound, "file_not_found")

	wantResponse(t, e.make("dir", "", "docs"), http.StatusNoContent, "")
	wantResponse(t, e.delete("docs"), http.StatusNoContent, "")
	e.wantHas("")
}

// TestEntries_GitIsNotTouched keeps git's own data, a repository in a folder that would be
// deleted, and the index and the commits of the repository of the workspace.
func TestEntries_GitIsNotTouched(t *testing.T) {
	t.Parallel()
	root := initGitTestRepo(t)
	e := entries{t: t, b: newStaticWorkspaceHandler(t, []string{root}), root: root}
	wantResponse(t, e.make("file", ".git", "hook"), http.StatusBadRequest, "file_protected")
	wantResponse(t, e.make("file", ".git/hooks", "pre-commit"), http.StatusBadRequest, "file_protected")
	// A disk that does not tell capitals apart finds the same folder.
	wantResponse(t, writeThroughExplorer(t, e.b, root, filepath.Join(root, ".Git", "config"), "x"), http.StatusBadRequest, "file_protected")
	wantResponse(t, e.rename(".git", "git"), http.StatusBadRequest, "file_protected")
	wantResponse(t, e.delete(".git", "true"), http.StatusBadRequest, "file_protected")
	wantResponse(t, e.delete(".GIT", "true"), http.StatusBadRequest, "file_protected")
	link(t, filepath.Join(root, ".git"), filepath.Join(root, "alias"))
	wantResponse(t, e.delete("alias/HEAD"), http.StatusBadRequest, "file_protected")
	wantResponse(t, e.delete("alias"), http.StatusNoContent, "")

	writeTestSpec(t, root, "vendor/lib/.git", "gitdir: elsewhere") // a working copy
	wantResponse(t, e.delete("vendor", "true"), http.StatusConflict, "folder_has_repository")
	e.wantHas("vendor/lib", ".git")
	if err := os.RemoveAll(filepath.Join(root, "vendor")); err != nil {
		t.Fatal(err)
	}

	head := gitOutput(t, root, "rev-parse", "HEAD")
	wantResponse(t, e.make("file", "", "new.txt"), http.StatusNoContent, "")
	wantResponse(t, e.rename("new.txt", "newer.txt"), http.StatusNoContent, "")
	if got := gitOutput(t, root, "status", "--porcelain"); got != "?? newer.txt" {
		t.Errorf("git status = %q, want one file that git does not know", got)
	}
	if got := gitOutput(t, root, "rev-parse", "HEAD"); got != head {
		t.Error("a change in the list of files made a commit")
	}
}

// TestEntries_FoldersOfTheWorkspace keeps the folders that the workspace is made of, also one
// that is in another, and changes nothing in a folder that is none of them.
func TestEntries_FoldersOfTheWorkspace(t *testing.T) {
	t.Parallel()
	root, elsewhere := t.TempDir(), t.TempDir()
	inner := filepath.Join(root, "apps", "web")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	e := entries{t: t, b: newStaticWorkspaceHandler(t, []string{root, inner}), root: root}
	wantResponse(t, e.delete("", "true"), http.StatusConflict, "file_is_workspace_folder")
	wantResponse(t, e.rename("", "other"), http.StatusConflict, "file_is_workspace_folder")
	for _, holds := range []string{"apps", "apps/web"} {
		wantResponse(t, e.delete(holds, "true"), http.StatusConflict, "file_is_workspace_folder")
		wantResponse(t, e.rename(holds, "other"), http.StatusConflict, "file_is_workspace_folder")
	}
	e.wantHas("apps", "web")

	other := entries{t: t, b: e.b, root: elsewhere}
	wantResponse(t, other.make("file", "", "a.txt"), http.StatusBadRequest, "")
	other.wantHas("")
}

// TestEntries_FolderWithoutPermission says that nothing has changed.
func TestEntries_FolderWithoutPermission(t *testing.T) {
	t.Parallel()
	e := newEntries(t)
	writeTestSpec(t, e.root, "a.txt", "text")
	testenv.MakeReadOnly(t, e.root)
	wantResponse(t, e.make("file", "", "b.txt"), http.StatusInternalServerError, "file_not_changed")
	wantResponse(t, e.rename("a.txt", "b.txt"), http.StatusInternalServerError, "file_not_changed")
	wantResponse(t, e.delete("a.txt"), http.StatusInternalServerError, "file_not_changed")
	e.wantHas("", "a.txt")
}
