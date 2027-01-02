// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// specInStatus returns a spec document in the given status.
func specInStatus(status spec.Status) string {
	return strings.Replace(testSpecValidated, "status: validated", "status: "+string(status), 1)
}

// transitionSpec posts one lifecycle action for one spec path.
func transitionSpec(t *testing.T, h *Board, action, path string) *httptest.ResponseRecorder {
	t.Helper()
	return doSpecTransition(t, h, map[string]any{"action": action, "path": path})
}

// simpleActions lists the single-spec lifecycle actions with a status each can
// start from and the status it leads to.
var simpleActions = []struct {
	action   string
	from, to spec.Status
	subject  string // commit subject after the spec path
}{
	{"validate", spec.StatusDrafted, spec.StatusValidated, "mark validated"},
	{"stale", spec.StatusComplete, spec.StatusStale, "mark stale"},
	{"unstale", spec.StatusStale, spec.StatusDrafted, "mark drafted"},
	{"dismiss-stale", spec.StatusComplete, spec.StatusComplete, "dismiss stale candidate"},
	{"force-complete", spec.StatusTesting, spec.StatusComplete, "mark complete (drift check skipped)"},
}

// seedActionSpecs writes one spec per action, in the status the action starts
// from, and commits them. It returns the path of each spec by action.
func seedActionSpecs(t *testing.T, ws string) map[string]string {
	t.Helper()
	paths := map[string]string{}
	for _, tc := range simpleActions {
		paths[tc.action] = "specs/local/" + tc.action + ".md"
		writeTestSpec(t, ws, paths[tc.action], specInStatus(tc.from))
	}
	initGitRepo(t, ws)
	runGit(t, ws, "add", "specs/")
	runGit(t, ws, "commit", "-m", "seed")
	return paths
}

// TestSpecRoute_TransitionIsCommitted runs each action in a git workspace. The
// spec file gets the new status, the response reports it, and the change is one
// commit that contains only the spec.
func TestSpecRoute_TransitionIsCommitted(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	paths := seedActionSpecs(t, ws)
	writeTestSpec(t, ws, "unrelated.txt", "left alone")
	for _, tc := range simpleActions {
		t.Run(tc.action, func(t *testing.T) {
			path := paths[tc.action]
			rec := transitionSpec(t, h, tc.action, path)
			wantResponse(t, rec, http.StatusOK, "")
			if got := decodeResponse[map[string]string](t, rec); got["path"] != path || got["status"] != string(tc.to) {
				t.Errorf("response = %+v, want %s at %s", got, tc.to, path)
			}
			if got := readStatus(t, ws, path); got != tc.to {
				t.Errorf("status on disk = %q, want %q", got, tc.to)
			}
			want := path + ": " + tc.subject + "\n\n" + path
			if got := gitOutput(t, ws, "show", "--name-only", "--format=%s", "HEAD"); got != want {
				t.Errorf("last commit = %q, want subject and files %q", got, want)
			}
		})
	}
}

// TestSpecRoute_TransitionSurvivesFailedCommit blocks git in two ways. The
// status change is kept on disk and reported as done; only the commit is
// missing.
func TestSpecRoute_TransitionSurvivesFailedCommit(t *testing.T) {
	t.Parallel()
	for name, block := range map[string]func(*testing.T, string){
		"index locked": lockGitIndex, "commit refused by a hook": rejectCommits,
	} {
		t.Run(name, func(t *testing.T) {
			h, ws := newTestHandlerWithWorkspaces(t)
			paths := seedActionSpecs(t, ws)
			block(t, ws)
			for _, tc := range simpleActions {
				if name != "index locked" && (tc.action == "stale" || tc.action == "unstale") {
					continue // the same commit as validate
				}
				wantResponse(t, transitionSpec(t, h, tc.action, paths[tc.action]), http.StatusOK, string(tc.to))
				if got := readStatus(t, ws, paths[tc.action]); got != tc.to {
					t.Errorf("%s: status on disk = %q, want %q", tc.action, got, tc.to)
				}
			}
			if got := lastCommitSubject(t, ws); got != "seed" {
				t.Errorf("last commit = %q, want none added", got)
			}
		})
	}
}

// TestSpecRoute_TransitionNeedsAWritableFolder answers 500 and leaves the spec
// as it was when the file cannot be replaced.
func TestSpecRoute_TransitionNeedsAWritableFolder(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	for _, tc := range simpleActions {
		t.Run(tc.action, func(t *testing.T) {
			h, ws := newTestHandlerWithWorkspaces(t)
			writeTestSpec(t, ws, path, specInStatus(tc.from))
			testenv.MakeReadOnly(t, filepath.Join(ws, "specs", "local"))
			wantResponse(t, transitionSpec(t, h, tc.action, path), http.StatusInternalServerError, "spec_not_saved")
			if got := readStatus(t, ws, path); got != tc.from {
				t.Errorf("status on disk = %q, want %q", got, tc.from)
			}
		})
	}
	t.Run("migrate", func(t *testing.T) {
		h, ws := newTestHandlerWithWorkspaces(t)
		writeTestSpec(t, ws, path, "# Notes\n")
		testenv.MakeReadOnly(t, filepath.Join(ws, "specs", "local"))
		wantResponse(t, transitionSpec(t, h, "migrate", path), http.StatusInternalServerError, "spec_not_saved")
	})
}

// TestSpecRoute_TransitionRefusals sends each action the same broken requests.
func TestSpecRoute_TransitionRefusals(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	const broken = "specs/local/broken.md"
	writeTestSpec(t, ws, broken, unparseableSpec)
	noFolder := newStaticWorkspaceHandler(t, nil)

	for _, action := range []string{"archive", "unarchive", "validate", "stale", "unstale", "dismiss-stale", "force-complete", "migrate"} {
		t.Run(action, func(t *testing.T) {
			extra := doSpecTransition(t, h, map[string]any{"action": action, "path": broken, "status": "complete"})
			wantResponse(t, extra, http.StatusBadRequest, "invalid_body")
			wantResponse(t, transitionSpec(t, h, action, ""), http.StatusBadRequest, "spec_path_missing")
			wantResponse(t, transitionSpec(t, h, action, "specs/local/none.md"), http.StatusNotFound, "spec_not_found")
			wantResponse(t, transitionSpec(t, noFolder, action, broken), http.StatusServiceUnavailable, "no_workspace")
			if action != "migrate" { // migrate reads files that are not specs yet
				wantResponse(t, transitionSpec(t, h, action, broken), http.StatusUnprocessableEntity, "spec_unreadable")
			}
		})
	}
}

// TestSpecRoute_MigrateCommitsAndSurvivesALock adopts a plain document. The
// adoption is committed, and with the index locked it is kept without a commit.
func TestSpecRoute_MigrateCommitsAndSurvivesALock(t *testing.T) {
	t.Parallel()
	const path = "specs/local/notes.md"
	for _, locked := range []bool{false, true} {
		h, ws := newTestHandlerWithWorkspaces(t)
		initGitRepo(t, ws)
		writeTestSpec(t, ws, path, "# Notes\n")
		runGit(t, ws, "add", path)
		runGit(t, ws, "commit", "-m", "notes")
		want := path + ": adopt spec frontmatter"
		if locked {
			lockGitIndex(t, ws)
			want = "notes"
		}
		wantResponse(t, transitionSpec(t, h, "migrate", path), http.StatusOK, string(spec.StatusDrafted))
		if got := readStatus(t, ws, path); got != spec.StatusDrafted {
			t.Errorf("locked=%v: status = %q, want drafted", locked, got)
		}
		if got := lastCommitSubject(t, ws); got != want {
			t.Errorf("locked=%v: last commit = %q, want %q", locked, got, want)
		}
	}
}

// TestSpecRoute_DismissTwiceCommitsOnce dismisses the same candidate twice in a
// day. The second request changes no byte, so it adds no commit.
func TestSpecRoute_DismissTwiceCommitsOnce(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	h, ws := newTestHandlerWithWorkspaces(t)
	initGitRepo(t, ws)
	writeTestSpec(t, ws, path, specInStatus(spec.StatusComplete))
	wantResponse(t, transitionSpec(t, h, "dismiss-stale", path), http.StatusOK, "")
	head := gitOutput(t, ws, "rev-parse", "HEAD")
	written, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	wantResponse(t, transitionSpec(t, h, "dismiss-stale", path), http.StatusOK, "")
	again, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(written) {
		t.Skip("the date changed between the two requests")
	}
	if got := gitOutput(t, ws, "rev-parse", "HEAD"); got != head {
		t.Errorf("the second dismissal made a commit")
	}
}

// TestSpecRoute_ArchiveSkipsArchivedChildren archives a parent whose child was
// archived in place before. The child keeps its status and only the parent is
// counted in the commit.
func TestSpecRoute_ArchiveSkipsArchivedChildren(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	writeTestSpec(t, ws, "specs/local/p.md", specInStatus(spec.StatusDrafted))
	writeTestSpec(t, ws, "specs/local/p/old.md", specInStatus(spec.StatusArchived))
	initGitRepo(t, ws)
	runGit(t, ws, "add", "specs/")
	runGit(t, ws, "commit", "-m", "seed")

	wantResponse(t, transitionSpec(t, h, "archive", "specs/local/p.md"), http.StatusOK, "archived")
	if got := lastCommitSubject(t, ws); got != "specs/local/p.md: archive" {
		t.Errorf("commit subject = %q, want the parent alone", got)
	}
	for _, p := range []string{"specs/local/p.md", "specs/local/p/old.md"} {
		if got := readStatus(t, ws, p); got != spec.StatusArchived {
			t.Errorf("status of %s = %q, want archived", p, got)
		}
	}
}

// TestSpecRoute_ArchiveRefusals leaves the spec where it is when a child cannot
// be read or the archive folder cannot be made.
func TestSpecRoute_ArchiveRefusals(t *testing.T) {
	t.Parallel()
	const path = "specs/local/p.md"
	cases := []struct {
		name  string
		setup func(t *testing.T, ws string)
		code  int
		text  string
	}{
		{"a child does not parse", func(t *testing.T, ws string) {
			writeTestSpec(t, ws, "specs/local/p/bad.md", unparseableSpec)
		}, http.StatusUnprocessableEntity, "bad.md"},
		{"the archive folder is a file", func(t *testing.T, ws string) {
			replaceWithFile(t, filepath.Join(ws, "specs", ".archive"))
		}, http.StatusInternalServerError, "spec_not_saved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, ws := newTestHandlerWithWorkspaces(t)
			writeTestSpec(t, ws, path, specInStatus(spec.StatusDrafted))
			tc.setup(t, ws)
			wantResponse(t, transitionSpec(t, h, "archive", path), tc.code, tc.text)
			s, err := spectest.At(ws, spec.Usual).Parse(path)
			if err != nil || s.Status != spec.StatusDrafted {
				t.Errorf("spec after the refusal = %+v, %v; want it drafted in place", s, err)
			}
		})
	}
}

// TestSpecRoute_ArchiveAndRestoreWithoutGit moves the spec both ways while the
// repository's index is locked: the files move and no commit is made.
func TestSpecRoute_ArchiveAndRestoreWithoutGit(t *testing.T) {
	t.Parallel()
	const path = "specs/local/p.md"
	h, ws := newTestHandlerWithWorkspaces(t)
	initGitRepo(t, ws)
	writeTestSpec(t, ws, path, specInStatus(spec.StatusDrafted))
	lockGitIndex(t, ws)

	place := spectest.At(ws, spec.Usual)
	live := filepath.Join(ws, "specs", "local", "p.md")
	archived := filepath.Join(ws, "specs", ".archive", "local", "p.md")
	for _, step := range []struct {
		action      string
		at, notAt   string
		status      spec.Status
		description string
	}{
		{"archive", archived, live, spec.StatusArchived, "archived"},
		{"unarchive", live, archived, spec.StatusDrafted, "restored"},
	} {
		wantResponse(t, transitionSpec(t, h, step.action, path), http.StatusOK, string(step.status))
		s, err := place.Parse(place.Address(step.at))
		if err != nil || s.Status != step.status {
			t.Errorf("%s spec = %+v, %v; want status %s at %s", step.description, s, err, step.status, step.at)
		}
		if _, err := os.Stat(step.notAt); err == nil {
			t.Errorf("%s spec is still at %s", step.description, step.notAt)
		}
	}
	if got := lastCommitSubject(t, ws); got != "init" {
		t.Errorf("last commit = %q, want none added", got)
	}
}

// TestSpecRoute_UnarchiveAfterLaterEdits brings a spec and the one below it back after both were
// changed in the archive: each has the status and the date that it had, and the later text.
func TestSpecRoute_UnarchiveAfterLaterEdits(t *testing.T) {
	t.Parallel()
	const path, below = "specs/local/p.md", "specs/local/p/below.md"
	f := newSpecRepo(t)
	writeTestSpec(t, f.ws, path, specInStatus(spec.StatusComplete))
	writeTestSpec(t, f.ws, below, specInStatus(spec.StatusStale))
	runGit(t, f.ws, "add", "specs/")
	runGit(t, f.ws, "commit", "-qm", "seed", "--", "specs/")
	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	edited := strings.Replace(specInStatus(spec.StatusArchived), "updated: 2026-01-01", "updated: 2020-02-02", 1)
	edited = strings.Replace(edited, "Implement something useful.", "Edited in the archive.", 1)
	writeTestSpec(t, f.ws, spec.ArchivePath(path), edited)
	writeTestSpec(t, f.ws, spec.ArchivePath(below), edited)
	runGit(t, f.ws, "commit", "-qm", "edit the archived specs", "--", "specs/")

	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, string(spec.StatusComplete))
	f.wantCommit(t, path+": unarchive", spec.ArchivePath(path), spec.ArchivePath(below), path, below)
	for path, status := range map[string]spec.Status{path: spec.StatusComplete, below: spec.StatusStale} {
		want := strings.Replace(specInStatus(status), "Implement something useful.", "Edited in the archive.", 1)
		if got := readTestFile(t, f.ws, path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

// TestSpecRoute_UnarchiveWhatIsLeft brings a parent back after one spec below it came back alone
// and another was deleted from the archive. Neither is touched again.
func TestSpecRoute_UnarchiveWhatIsLeft(t *testing.T) {
	t.Parallel()
	const path, alone, deleted, last = "specs/local/p.md", "specs/local/p/alone.md", "specs/local/p/deleted.md", "specs/local/p/last.md"
	f := newSpecRepo(t)
	for _, each := range []string{path, alone, deleted, last} {
		writeTestSpec(t, f.ws, each, specInStatus(spec.StatusComplete))
	}
	runGit(t, f.ws, "add", "specs/")
	runGit(t, f.ws, "commit", "-qm", "seed", "--", "specs/")
	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	wantResponse(t, transitionSpec(t, f.h, "unarchive", alone), http.StatusOK, string(spec.StatusDrafted))
	runGit(t, f.ws, "rm", "-q", spec.ArchivePath(deleted))
	runGit(t, f.ws, "commit", "-qm", "condense", "--", "specs/")

	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, string(spec.StatusComplete))
	f.wantCommit(t, path+": unarchive", spec.ArchivePath(path), spec.ArchivePath(last), path, last)
	if _, err := os.Stat(filepath.Join(f.ws, "specs", ".archive")); err == nil {
		t.Error("an empty archive is left")
	}
}

// TestSpecRoute_UnarchiveIntoABlockedFolder keeps the archived copy when the
// spec's own folder cannot be made.
func TestSpecRoute_UnarchiveIntoABlockedFolder(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	writeTestSpec(t, ws, "specs/.archive/local/p.md", specInStatus(spec.StatusArchived))
	replaceWithFile(t, filepath.Join(ws, "specs", "local"))
	wantResponse(t, transitionSpec(t, h, "unarchive", "specs/local/p.md"), http.StatusInternalServerError, "spec_not_saved")
	if _, err := os.Stat(filepath.Join(ws, "specs", ".archive", "local", "p.md")); err != nil {
		t.Errorf("the archived copy is gone: %v", err)
	}
}

// TestSpecRoute_ArchiveIgnoresAnUnknownTask archives a spec whose task link
// names no task on the board.
func TestSpecRoute_ArchiveIgnoresAnUnknownTask(t *testing.T) {
	t.Parallel()
	for _, link := range []string{"task-1", uuid.NewString()} {
		h, ws := newTestHandlerWithWorkspaces(t)
		writeDispatchedSpec(t, ws, "specs/local/a.md", link)
		wantResponse(t, transitionSpec(t, h, "archive", "specs/local/a.md"), http.StatusOK, "archived")
	}
}

// TestSpecRoute_TreeSkipsAnUnreadableFolder serves the specs of one workspace
// folder when the other has a file in place of specs/.
func TestSpecRoute_TreeSkipsAnUnreadableFolder(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a file in place of specs/ reads as a missing folder on Windows")
	}
	bad, good := t.TempDir(), t.TempDir()
	replaceWithFile(t, filepath.Join(bad, "specs"))
	writeSpecFile(t, good, "local/a.md", "A")
	h := newHandlerForFolders(t, bad, good)

	type node struct {
		Path string `json:"path"`
	}
	got := decodeResponse[struct {
		Nodes  []node `json:"nodes"`
		Groups []struct {
			Workspace string `json:"workspace"`
		} `json:"groups"`
	}](t, callRoute(t, h.GetSpecTree, http.MethodGet, "/api/specs/tree", ""))
	if len(got.Nodes) != 1 || got.Nodes[0].Path != "specs/local/a.md" {
		t.Errorf("nodes = %+v, want the one readable spec", got.Nodes)
	}
	if len(got.Groups) != 1 || got.Groups[0].Workspace != good {
		t.Errorf("groups = %+v, want only the readable folder", got.Groups)
	}
	if got := fetchStaleCandidates(t, h); len(got) != 0 {
		t.Errorf("stale candidates = %+v, want none", got)
	}
	rec := callRoute(t, h.DismissAllStaleCandidates, http.MethodPost, "/api/specs/dismiss-stale-candidates", "")
	wantResponse(t, rec, http.StatusOK, `"dismissed":0`)
}

// TestSpecRoute_DismissAll covers the ways a bulk dismissal does less than
// asked: no workspace, a commit that cannot be made, and a spec that cannot be
// rewritten.
func TestSpecRoute_DismissAll(t *testing.T) {
	t.Parallel()
	dismiss := func(h *Board) *httptest.ResponseRecorder {
		return callRoute(t, h.DismissAllStaleCandidates, http.MethodPost, "/api/specs/dismiss-stale-candidates", "")
	}
	seed := func(t *testing.T) (*Board, string) {
		h, ws := newTestHandlerWithWorkspaces(t)
		initGitRepo(t, ws)
		writeTestSpec(t, ws, "specs/done.md", specInStatus(spec.StatusComplete))
		writeTestSpec(t, ws, "internal/test/a.go", "package test\n")
		runGit(t, ws, "add", ".")
		runGit(t, ws, "commit", "-m", "seed")
		return h, ws
	}
	t.Run("no folder", func(t *testing.T) {
		wantResponse(t, dismiss(newStaticWorkspaceHandler(t, nil)), http.StatusServiceUnavailable, "no_workspace")
	})
	t.Run("index locked", func(t *testing.T) {
		h, ws := seed(t)
		lockGitIndex(t, ws)
		wantResponse(t, dismiss(h), http.StatusOK, `"dismissed":1`)
		if got := lastCommitSubject(t, ws); got != "seed" {
			t.Errorf("last commit = %q, want none added", got)
		}
		if got := fetchStaleCandidates(t, h); len(got) != 0 {
			t.Errorf("candidates after dismissing = %+v, want none", got)
		}
	})
	t.Run("spec folder read-only", func(t *testing.T) {
		h, ws := seed(t)
		testenv.MakeReadOnly(t, filepath.Join(ws, "specs"))
		wantResponse(t, dismiss(h), http.StatusOK, `"dismissed":0`)
		if got := fetchStaleCandidates(t, h); len(got) != 1 {
			t.Errorf("candidates = %+v, want the spec still flagged", got)
		}
	})
	t.Run("not a git repository", func(t *testing.T) {
		h, ws := newTestHandlerWithWorkspaces(t)
		writeTestSpec(t, ws, "specs/done.md", specInStatus(spec.StatusComplete))
		wantResponse(t, dismiss(h), http.StatusOK, `"dismissed":0`)
	})
}

// TestSpecRoute_StreamEnds covers how the spec stream ends without a request to
// stop: a connection that cannot stream, a client that never reads, and one
// that leaves before a heartbeat.
func TestSpecRoute_StreamEnds(t *testing.T) {
	h, _ := newTestHandlerWithWorkspaces(t)
	w := newNonFlushingWriter()
	h.SpecTreeStream(w, httptest.NewRequest(http.MethodGet, "/api/specs/stream", nil))
	if w.code != http.StatusInternalServerError {
		t.Errorf("status without streaming = %d, want 500", w.code)
	}

	setKeepalive(t, 5*time.Millisecond)
	for _, after := range []string{"", "event: heartbeat"} {
		client := newDroppedClient(after)
		done, _ := startStream(t, h.SpecTreeStream, client, "/api/specs/stream")
		waitClosed(t, done)
		if !strings.Contains(client.text(), after) {
			t.Errorf("stream ended before %q was sent:\n%s", after, client.text())
		}
	}
}

// setKeepalive changes the interval between heartbeats for one test.
func setKeepalive(t *testing.T, d time.Duration) {
	t.Helper()
	orig := constants.SSEKeepaliveInterval
	constants.SSEKeepaliveInterval = d
	t.Cleanup(func() { constants.SSEKeepaliveInterval = orig })
}

// waitClosed fails the test when a streaming handler does not return in time.
func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()
	testwait.For(t, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}
