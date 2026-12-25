// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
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
		if got := (roundCommit{subject: subject}).summary(); got != want {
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
