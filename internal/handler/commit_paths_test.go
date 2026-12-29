// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
)

// stageUserWork stages one file and edits another below specs/, as a user does
// who is preparing a commit of their own.
func stageUserWork(t *testing.T, ws string) {
	t.Helper()
	writeTestSpec(t, ws, "specs/local/mine-staged.md", "staged by the user\n")
	runGit(t, ws, "add", "specs/local/mine-staged.md")
	writeTestSpec(t, ws, "specs/local/mine-edited.md", "not staged by the user\n")
}

// wantCommitOf fails unless the last commit holds exactly the given files and
// the user's work is as stageUserWork left it.
func wantCommitOf(t *testing.T, ws string, files ...string) {
	t.Helper()
	got := strings.Split(gitOutput(t, ws, "show", "--no-renames", "--name-only", "--format=", "HEAD"), "\n")
	slices.Sort(files)
	if !slices.Equal(got, files) {
		t.Errorf("the commit holds %q, want %q", got, files)
	}
	if status := gitOutput(t, ws, "status", "--porcelain"); status != "A  specs/local/mine-staged.md\n?? specs/local/mine-edited.md" {
		t.Errorf("the user's work changed:\n%s", status)
	}
}

func TestCommitPaths_SpecActions(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	paths := seedActionSpecs(t, ws)
	stageUserWork(t, ws)
	for _, tc := range simpleActions {
		t.Run(tc.action, func(t *testing.T) {
			wantResponse(t, transitionSpec(t, h, tc.action, paths[tc.action]), http.StatusOK, "")
			wantCommitOf(t, ws, paths[tc.action])
		})
	}
}

func TestCommitPaths_ArchiveAndUnarchive(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	initGitRepo(t, ws)
	files := []string{"specs/local/a.md", "specs/local/a/child.md", "specs/local/a/figure.svg"}
	archived := []string{"specs/.archive/local/a.md", "specs/.archive/local/a/child.md", "specs/.archive/local/a/figure.svg"}
	writeTestSpec(t, ws, files[0], specInStatus(spec.StatusComplete))
	writeTestSpec(t, ws, files[1], specInStatus(spec.StatusStale))
	writeTestSpec(t, ws, files[2], "<svg/>")
	// A child archived before its parent leaves the parent's directory in the
	// archive.
	writeTestSpec(t, ws, "specs/.archive/local/a/earlier.md", specInStatus(spec.StatusArchived))
	runGit(t, ws, "add", ".")
	runGit(t, ws, "commit", "-m", "seed")
	stageUserWork(t, ws)

	wantResponse(t, transitionSpec(t, h, "archive", files[0]), http.StatusOK, "")
	wantCommitOf(t, ws, slices.Concat(files, archived)...)
	if _, err := os.Stat(filepath.Join(ws, "specs/local/a")); !os.IsNotExist(err) {
		t.Errorf("the emptied directory is still there: %v", err)
	}

	wantResponse(t, transitionSpec(t, h, "unarchive", files[0]), http.StatusOK, "")
	wantCommitOf(t, ws, slices.Concat(files, archived)...)
	if got := readSpecStatus(t, ws, files[1]); got != string(spec.StatusStale) {
		t.Errorf("status of the child = %q, want the one before the archive", got)
	}
}

// A spec that was moved into the archive by hand has no archive commit to undo.
func TestCommitPaths_UnarchiveWithoutArchiveCommit(t *testing.T) {
	t.Parallel()
	h, ws := newTestHandlerWithWorkspaces(t)
	initGitRepo(t, ws)
	writeTestSpec(t, ws, "specs/.archive/local/a.md", specInStatus(spec.StatusArchived))
	runGit(t, ws, "add", ".")
	runGit(t, ws, "commit", "-m", "seed")
	stageUserWork(t, ws)
	wantResponse(t, transitionSpec(t, h, "unarchive", "specs/local/a.md"), http.StatusOK, "")
	wantCommitOf(t, ws, "specs/.archive/local/a.md", "specs/local/a.md")
}

func TestCommitPaths_PlanningRoundAndUndo(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	const written = "specs/local/a.md"
	f := newTurnFixture(t, []string{ws}, scriptedTurn{
		stdout:   agentReply("s1", "Wrote the spec."),
		onLaunch: func() { writeTestSpec(t, ws, written, "# A\n") },
	})
	stageUserWork(t, ws)

	f.sendAccepted(t, map[string]any{"message": "write a spec"})
	wantCommitOf(t, ws, written)

	wantResponse(t, f.undo(t), http.StatusOK, `"files_reverted":["`+written+`"]`)
	wantCommitOf(t, ws, written)
	if _, err := os.Stat(filepath.Join(ws, written)); !os.IsNotExist(err) {
		t.Errorf("the undone spec is still there: %v", err)
	}
}

// The file a slash command creates belongs to the round, although it is
// written before the agent starts.
func TestCommitPaths_SlashCommand(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	f := newTurnFixture(t, []string{ws}, scriptedTurn{stdout: agentReply("s1", "Done.")})
	stageUserWork(t, ws)
	f.sendAccepted(t, map[string]any{"message": "/create Login page"})
	wantCommitOf(t, ws, "specs/README.md", "specs/local/login-page.md")
}

// TestCommitPaths_SpecNamedInAnyLanguage names the file of a spec in the letters of what was
// asked for, commits it, and takes it back.
func TestCommitPaths_SpecNamedInAnyLanguage(t *testing.T) {
	t.Parallel()
	ws := initGitTestRepo(t)
	runGit(t, ws, "config", "core.quotePath", "false") // for the names in this test
	f := newTurnFixture(t, []string{ws}, scriptedTurn{stdout: agentReply("s1", "Done.")})
	stageUserWork(t, ws)
	f.sendAccepted(t, map[string]any{"message": "/create 深色模式。跟随系统设置。"})
	wantCommitOf(t, ws, "specs/README.md", "specs/local/深色模式.md")
	wantResponse(t, f.undo(t), http.StatusOK, "specs/local/深色模式.md")
	if _, err := os.Stat(filepath.Join(ws, "specs/local/深色模式.md")); !os.IsNotExist(err) {
		t.Errorf("the undone spec is still there: %v", err)
	}
}
