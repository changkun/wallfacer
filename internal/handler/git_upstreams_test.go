// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// The page of the folders is brought up to date every few seconds, so git is started only when
// something has changed.
func TestGitStatus_WithoutAStartOfGit(t *testing.T) {
	repo := setupRepoWithOrigin(t, "theirs.txt")
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	gitRun(t, repo, "fetch", "-q")
	gitRun(t, repo, "checkout", "-q", "-b", "work", "--track", "origin/main")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "mine")
	status := func() string {
		w := httptest.NewRecorder()
		h.GitStatus(w, httptest.NewRequest(http.MethodGet, "/api/git/status", nil))
		return w.Body.String()
	}
	const want = `"branch":"work"`
	first := status()
	for _, part := range []string{`"is_git_repo":true`, want, `"origin.git"`, `"has_remote":true`, `"ahead_count":1`, `"behind_count":0`, `"main_branch":"main"`, `"behind_main_count":0`} {
		if !strings.Contains(strings.ReplaceAll(first, filepath.ToSlash(filepath.Dir(repo))+"/", ""), part) {
			t.Errorf("the answer is %s, without %s", first, part)
		}
	}
	t.Run("again", func(t *testing.T) {
		t.Setenv("PATH", "")
		if again := status(); again != first {
			t.Errorf("the answer is %s, was %s", again, first)
		}
	})
	gitRun(t, repo, "reset", "-q", "--hard", "HEAD~2")
	if now := status(); !strings.Contains(now, `"ahead_count":0,"behind_count":1`) || !strings.Contains(now, `"behind_main_count":1`) {
		t.Errorf("after the commits are gone, the answer is %s", now)
	}
}

// TestGitStatusStream_FetchesWhileSomebodyLooks has a remote on no host that Wallfacer knows, to which
// another person pushes. The number of commits to pull goes up without a press, also after the remote
// was away for a while.
func TestGitStatusStream_FetchesWhileSomebodyLooks(t *testing.T) {
	t.Parallel()
	repo := setupRepoWithOrigin(t, "theirs.txt")
	h, _ := newTestHandlerWithWorkspacesFromRepo(t, repo)
	origin, other := filepath.Join(filepath.Dir(repo), "origin.git"), filepath.Join(filepath.Dir(repo), "other")
	push := func() {
		gitRun(t, other, "commit", "--allow-empty", "-m", "one more")
		gitRun(t, other, "push", "origin", "main")
	}
	synctest.Test(t, func(t *testing.T) {
		rec := newSyncSSERecorder()
		ended, leave := startStream(t, h.GitStatusStream, rec, "/api/git/stream")
		wantLast := func(when, want string) {
			t.Helper()
			synctest.Wait()
			body := rec.body()
			if last := body[strings.LastIndex(body, `"behind_count"`):]; !strings.HasPrefix(last, `"behind_count":`+want+",") {
				t.Errorf("%s: the last event has %.20q, want %s commits to pull", when, last, want)
			}
		}
		time.Sleep(gitPollInterval + time.Second)
		wantLast("when the page is opened", "1")

		push()
		time.Sleep(fetchEvery + fetchLook + gitPollInterval)
		wantLast("some minutes later", "2")

		gitRun(t, repo, "remote", "set-url", "origin", origin+"-is-away")
		push()
		time.Sleep(2 * fetchEvery)
		wantLast("while the remote is away", "2")
		gitRun(t, repo, "remote", "set-url", "origin", origin)
		time.Sleep(4 * fetchEvery)
		wantLast("when the remote is back", "3")

		gitRun(t, repo, "branch", "--unset-upstream")
		push()
		time.Sleep(2 * fetchEvery)
		if got := gitRun(t, repo, "rev-list", "--count", "HEAD..origin/main"); got != "3" {
			t.Errorf("a branch that follows none has fetched: %s commits, want 3", got)
		}

		leave()
		<-ended // and with it what fetches: nobody looks any more
	})
}
