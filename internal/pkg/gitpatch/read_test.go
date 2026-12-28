// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitpatch_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestRead reads a short change whole, and of a long one no more than the most that is shown.
func TestRead(t *testing.T) {
	t.Parallel()
	dir := testrepo.New(t, "a.txt", "a\n")
	change := func(text string) (string, bool) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		patch, cut, err := gitpatch.Read(t.Context(), dir, "diff", "HEAD", "--")
		if err != nil {
			t.Fatal(err)
		}
		return patch, cut
	}
	if patch, cut := change("b\n"); cut || !strings.HasSuffix(patch, "-a\n+b\n") {
		t.Errorf("a short change is %q, cut %t", patch, cut)
	}
	if patch, cut := change(strings.Repeat("long\n", gitpatch.Most/5)); !cut || len(patch) != gitpatch.Most {
		t.Errorf("a long change has %d bytes, cut %t", len(patch), cut)
	}
	if err := exec.CommandContext(t.Context(), "git", "-C", dir, "rev-parse", "nothing").Run(); err == nil {
		t.Fatal("the repository knows what it does not have")
	}
	if _, _, err := gitpatch.Read(t.Context(), dir, "diff", "nothing", "--"); err == nil {
		t.Error("a change from an unknown commit has no error")
	}
}
