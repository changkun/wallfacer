// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestExtractDispatchedTaskIDs(t *testing.T) {
	a := uuid.New().String()
	b := uuid.New().String()
	diff := "" +
		"diff --git a/specs/x.md b/specs/x.md\n" +
		"+++ b/specs/x.md\n" +
		"@@\n" +
		"-dispatched_task_id: 00000000-0000-0000-0000-000000000000\n" +
		"+dispatched_task_id: " + a + "\n" +
		"+title: foo\n" +
		"+dispatched_task_id: " + b + "\n" +
		"+dispatched_task_id: not-a-uuid\n" +
		"+dispatched_task_id: " + a + "\n" // duplicate

	got := extractDispatchedTaskIDs(diff)
	if len(got) != 2 {
		t.Fatalf("extracted %d ids, want 2: %v", len(got), got)
	}
	if got[0].String() != a {
		t.Errorf("ids[0] = %s, want %s", got[0], a)
	}
	if got[1].String() != b {
		t.Errorf("ids[1] = %s, want %s", got[1], b)
	}

	// Empty diff → no ids.
	if len(extractDispatchedTaskIDs("")) != 0 {
		t.Errorf("empty diff should yield 0 ids")
	}

	// Diff-header lines like "+++ b/specs/..." must not match.
	headerOnly := "+++ b/specs/foo.md\n--- a/specs/foo.md\n"
	if len(extractDispatchedTaskIDs(headerOnly)) != 0 {
		t.Errorf("diff-header-only should yield 0 ids")
	}
}

func TestRoundCommit_Summary(t *testing.T) {
	for subject, want := range map[string]string{
		"specs/local/auth(plan): add OAuth breakdown":        "add OAuth breakdown",
		"specs/local/coordination/foo(plan): draft proposal": "draft proposal",
		"specs(plan):":               "",
		"internal/runner: unrelated": "",
	} {
		if got := (roundCommit{Subject: subject}).summary(); got != want {
			t.Errorf("summary of %q = %q, want %q", subject, got, want)
		}
	}
}

// TestBuildRevertSubject_MultibyteTruncation guards against slicing a multi-byte
// summary at a raw byte boundary, which would cut a rune in half.
func TestBuildRevertSubject_MultibyteTruncation(t *testing.T) {
	// The leading "a" shifts the 80-byte boundary into the middle of a 3-byte
	// rune; a raw byte slice would yield invalid UTF-8.
	got := buildRevertSubject("a"+strings.Repeat("世", 100), 3)
	if !utf8.ValidString(got) {
		t.Fatalf("revert subject is not valid UTF-8: %q", got)
	}
	if n := utf8.RuneCountInString(got); n > 80 {
		t.Errorf("subject rune count = %d, want <= 80", n)
	}
}

// TestUndoRound_NewestOfTwoFolders takes back the round that was committed last,
// also when the first folder has an older one with a higher number.
func TestUndoRound_NewestOfTwoFolders(t *testing.T) {
	first, second := spectest.Repo(t), spectest.Repo(t)
	at := func(when, ws, name string) {
		t.Helper()
		t.Setenv("GIT_COMMITTER_DATE", when)
		snapshot := SnapshotSpecs(t.Context(), spectest.In(ws))
		spectest.WriteSpec(t, ws, name, "validated", "Text of "+name, nil, nil)
		round := Round{Message: "write " + name, Reply: "Wrote it.", Thread: "chat"}
		if _, err := commitSince(t.Context(), snapshot[0], round, nil); err != nil {
			t.Fatal(err)
		}
	}
	at("2026-01-01T10:00:00Z", first, "a.md")
	at("2026-01-01T10:01:00Z", first, "b.md")
	at("2026-01-01T10:02:00Z", second, "c.md")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-01T10:03:00Z")

	for _, want := range []UndoneRound{
		{Workspace: second, Files: []string{"specs/c.md"}},
		{Workspace: first, Files: []string{"specs/b.md"}},
		{Workspace: first, Files: []string{"specs/a.md"}},
	} {
		got, err := UndoRound(t.Context(), spectest.In(first, second), "chat")
		if err != nil || got.Workspace != want.Workspace || !slices.Equal(got.Files, want.Files) {
			t.Errorf("undid %v in %s (%v), want %v in %s", got.Files, got.Workspace, err, want.Files, want.Workspace)
		}
	}
	if _, err := UndoRound(t.Context(), spectest.In(first, second), "chat"); !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("error = %v, want ErrNothingToUndo", err)
	}
}

// The first commit of a repository can be a round, and is undone like the others. It is found
// whatever the person has set for the searches of their own.
func TestUndoRound_OfTheFirstCommit(t *testing.T) {
	ws, task := t.TempDir(), uuid.New()
	testrepo.Init(t, ws)
	spectest.Git(t, ws, "config", "grep.patternType", "fixed")
	undo := func() (UndoneRound, error) { return UndoRound(t.Context(), spectest.In(ws), "chat") }
	if _, err := undo(); !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("without a commit: %v", err)
	}
	before := SnapshotSpecs(t.Context(), spectest.In(ws))
	spectest.Write(t, ws, "specs/a.md", strings.Replace(spectest.Validated, "dispatched_task_id: null", "dispatched_task_id: "+task.String(), 1))
	if n, err := commitSince(t.Context(), before[0], Round{Message: "write", Reply: "Wrote it.", Thread: "chat"}, nil); err != nil || n != 1 {
		t.Fatalf("round %d: %v", n, err)
	}
	undone, err := undo()
	if err != nil || undone.Round != 1 || !slices.Equal(undone.Files, []string{"specs/a.md"}) || !slices.Equal(undone.Tasks, []uuid.UUID{task}) {
		t.Errorf("undid %+v: %v", undone, err)
	}
	if _, err := undo(); !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("after that: %v", err)
	}
}

// A repository that cannot be read does not say that there is nothing to undo.
func TestUndoRound_WhenGitCannotRead(t *testing.T) {
	ws := spectest.Repo(t)
	if _, err := UndoRound(t.Context(), spectest.In(ws), "thread"); !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("without a round: %v", err)
	}
	head := spectest.Git(t, ws, "rev-parse", "HEAD")
	if err := os.Remove(filepath.Join(ws, ".git", "objects", head[:2], head[2:])); err != nil {
		t.Fatal(err)
	}
	if _, err := UndoRound(t.Context(), spectest.In(ws), "thread"); err == nil || errors.Is(err, ErrNothingToUndo) {
		t.Errorf("with a commit that is lost: %v", err)
	}
}
