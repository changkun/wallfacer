// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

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

		leave()
		<-ended // and with it what fetches: nobody looks any more
	})
}
