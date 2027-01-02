// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// gitHeadFiles returns the file paths changed by the commit at HEAD.
func gitHeadFiles(t *testing.T, dir string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD").Output()
	if err != nil {
		t.Fatalf("git diff-tree: %v", err)
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// gitStaged returns the paths currently staged in the index.
func gitStaged(t *testing.T, dir string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "diff", "--cached", "--name-only").Output()
	if err != nil {
		t.Fatalf("git diff --cached: %v", err)
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestCommitExplorerEdit_NewFile(t *testing.T) {
	t.Parallel()
	ws := spectest.Repo(t)
	spectest.Write(t, ws, "specs/foo.md", "# Foo\n")

	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/foo.md"); err != nil {
		t.Fatalf("commitExplorerEdit: %v", err)
	}

	if got := testrepo.Git(t, ws, "log", "-1", "--format=%s"); got != "specs/foo.md(edit): update foo.md" {
		t.Fatalf("unexpected HEAD subject %q", got)
	}
	msg := testrepo.Git(t, ws, "log", "-1", "--format=%B")
	if !strings.Contains(msg, "\nEdit-Source: explorer") {
		t.Fatalf("missing Edit-Source trailer in:\n%s", msg)
	}
	if files := gitHeadFiles(t, ws); len(files) != 1 || files[0] != "specs/foo.md" {
		t.Fatalf("expected only specs/foo.md committed, got %v", files)
	}
}

// The Edit-Source trailer must be grep-queryable, the durable contract that
// makes an explorer edit revertible by the same mechanism the planning path
// uses (git log --grep + git revert).
func TestCommitExplorerEdit_TrailerGrepQueryable(t *testing.T) {
	t.Parallel()
	ws := spectest.Repo(t)
	spectest.Write(t, ws, "specs/foo.md", "# Foo\n")
	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/foo.md"); err != nil {
		t.Fatalf("commitExplorerEdit: %v", err)
	}

	out, err := exec.Command("git", "-C", ws, "log", "--format=%H", "--grep=^Edit-Source: ").Output()
	if err != nil {
		t.Fatalf("git log --grep: %v", err)
	}
	if strings.TrimSpace(string(out)) == "" {
		t.Fatal("Edit-Source commit not found by git log --grep")
	}
}

// The whole reason for the partial-commit pathspec is isolation: an explorer
// save must commit only the saved file, never sweeping in unrelated staged or
// working-tree changes from a concurrent task or planning round.
func TestCommitExplorerEdit_IsolatesUnrelatedChanges(t *testing.T) {
	t.Parallel()
	ws := spectest.Repo(t)

	// An unrelated change staged in the index, plus an unrelated dirty file.
	spectest.Write(t, ws, "specs/staged.md", "staged\n")
	testrepo.Git(t, ws, "add", "specs/staged.md")
	spectest.Write(t, ws, "specs/dirty.md", "dirty\n")

	// The explorer save.
	spectest.Write(t, ws, "specs/saved.md", "saved\n")
	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/saved.md"); err != nil {
		t.Fatalf("commitExplorerEdit: %v", err)
	}

	if files := gitHeadFiles(t, ws); len(files) != 1 || files[0] != "specs/saved.md" {
		t.Fatalf("commit must contain only specs/saved.md, got %v", files)
	}
	// The unrelated staged file remains staged, uncommitted.
	if staged := gitStaged(t, ws); len(staged) != 1 || staged[0] != "specs/staged.md" {
		t.Fatalf("expected specs/staged.md still staged, got %v", staged)
	}
	// The unrelated dirty file remains uncommitted in the working tree.
	out, _ := exec.Command("git", "-C", ws, "status", "--porcelain", "--", "specs/dirty.md").Output()
	if strings.TrimSpace(string(out)) == "" {
		t.Fatal("expected specs/dirty.md to remain uncommitted")
	}
}

func TestCommitExplorerEdit_NonGitWorkspace(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/foo.md", "# Foo\n")

	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/foo.md"); err != nil {
		t.Fatalf("non-git workspace must not error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".git")); !os.IsNotExist(err) {
		t.Fatal("non-git workspace must not gain a .git directory")
	}
}

func TestCommitExplorerEdit_IdenticalContentNoOp(t *testing.T) {
	t.Parallel()
	ws := spectest.Repo(t)
	spectest.Write(t, ws, "specs/foo.md", "# Foo\n")
	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/foo.md"); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	before := testrepo.Git(t, ws, "rev-parse", "HEAD")

	// Re-save identical content: no change, so no new commit.
	if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), "specs/foo.md"); err != nil {
		t.Fatalf("no-op commit: %v", err)
	}
	if after := testrepo.Git(t, ws, "rev-parse", "HEAD"); after != before {
		t.Fatalf("identical re-save produced a commit: before=%s after=%s", before, after)
	}
}

func TestCommitExplorerEdit_LiteralPathspec(t *testing.T) {
	t.Parallel()
	for _, saved := range []string{"*.md", ":(glob)*.md", "[ab].md", "nested/[ab].md", "-a.md"} {
		t.Run(saved, func(t *testing.T) {
			if runtime.GOOS == "windows" && strings.ContainsAny(saved, ":*") {
				t.Skip("Windows filenames cannot contain colons or asterisks; bracket pathspecs still run")
			}
			ws := spectest.Repo(t)
			spectest.Write(t, ws, "a.md", "staged\n")
			testrepo.Git(t, ws, "add", "a.md")
			spectest.Write(t, ws, "b.md", "unstaged\n")
			spectest.Write(t, ws, saved, "saved\n")
			if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), saved); err != nil {
				t.Fatalf("commitExplorerEdit: %v", err)
			}
			if files := gitHeadFiles(t, ws); len(files) != 1 || files[0] != saved {
				t.Errorf("commit must contain only %q, got %v", saved, files)
			}
			if staged := gitStaged(t, ws); len(staged) != 1 || staged[0] != "a.md" {
				t.Errorf("unrelated staged file changed: %v", staged)
			}
			got, err := exec.Command("git", "-C", ws, "ls-files", "--", "b.md").Output()
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(got)) != "" {
				t.Errorf("unrelated untracked file became tracked: %q", got)
			}
			before := testrepo.Git(t, ws, "log", "-1", "--format=%B")
			if err := commitExplorerEdit(context.Background(), computer.New().Repository(ws), saved); err != nil {
				t.Fatalf("identical re-save: %v", err)
			}
			if after := testrepo.Git(t, ws, "log", "-1", "--format=%B"); after != before {
				t.Errorf("identical re-save created a commit: %q", after)
			}
		})
	}
}
