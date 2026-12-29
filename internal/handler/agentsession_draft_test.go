// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
)

// TestAgentTurn_DraftsWhatItHasWritten makes a vague spec drafted when the agent has written its
// text, in the commit of the round, and in a folder without git. It leaves every other vague spec
// as it is. Undo takes the status back with the text.
func TestAgentTurn_DraftsWhatItHasWritten(t *testing.T) {
	t.Parallel()
	repo, plain := initGitTestRepo(t), t.TempDir()
	writeFanoutSpec(t, repo, "local/sketch.md", "vague", "An idea.", nil, nil)
	writeFanoutSpec(t, repo, "local/untouched.md", "vague", "Another idea.", nil, nil)
	writeFanoutSpec(t, repo, "ideas.md", "vague", "What is left.", nil, nil)
	writeTestSpec(t, repo, "specs/README.md", "| Spec | Status |\n|---|---|\n| [sketch.md](local/sketch.md) | Vague |\n")
	runGit(t, repo, "add", ".")
	runGit(t, repo, "commit", "-m", "specs")
	writeFanoutSpec(t, plain, "app/menu.md", "vague", "A menu.", nil, nil)
	write := func(folder, path, text string) {
		file := filepath.Join(folder, "specs", path)
		before := readTestFile(t, folder, filepath.Join("specs", path))
		if err := os.WriteFile(file, []byte(before+"\n"+text+"\n"), 0o644); err != nil {
			t.Error(err)
		}
	}
	f := newTurnFixture(t, []string{repo, plain}, scriptedTurn{
		stdout: agentSays("/spec-new specs/app/asked.md title=\"Asked\"\nIt has a text.\n/spec-new specs/app/empty.md title=\"Empty\"\n") + agentReply("s1", "Done."),
		onLaunch: func() {
			write(repo, "local/sketch.md", "It works like this.")
			write(repo, "ideas.md", "One more.")
			write(plain, "app/menu.md", "It opens.")
		},
	})
	f.sendAccepted(t, map[string]any{"message": "write them"})

	for _, tc := range []struct {
		folder, path string
		want         spec.Status
	}{
		{repo, "specs/local/sketch.md", spec.StatusDrafted},
		{plain, "specs/app/asked.md", spec.StatusDrafted},
		{plain, "specs/app/menu.md", spec.StatusDrafted},
		{repo, "specs/local/untouched.md", spec.StatusVague},
		{plain, "specs/app/empty.md", spec.StatusVague},
		{repo, "specs/ideas.md", spec.StatusVague},
	} {
		if got := readStatus(t, tc.folder, tc.path); got != tc.want {
			t.Errorf("%s is %s, want %s", tc.path, got, tc.want)
		}
	}
	if left := gitOutput(t, repo, "status", "--porcelain"); left != "" {
		t.Errorf("the round left out:\n%s", left)
	}
	if roadmap := readTestFile(t, repo, "specs/README.md"); !strings.Contains(roadmap, "| Drafted |") {
		t.Errorf("the roadmap does not say that the spec is drafted:\n%s", roadmap)
	}

	wantResponse(t, f.undo(t), http.StatusOK, "sketch.md")
	if got := readStatus(t, repo, "specs/local/sketch.md"); got != spec.StatusVague {
		t.Errorf("after the undo it is %s", got)
	}
}
