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
)

// A patch is the same with and without what a person may have set.
func TestArgs_WithoutTheSettingsOfThePerson(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=A", "-c", "user.email=a@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", args, err, out)
		}
		return string(out)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write(".gitattributes", "*.txt diff=own\n")
	write("a.txt", "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	write("a.txt", "two\n")
	args := gitpatch.Args("diff", "HEAD", "--", "a.txt")
	plain := git(args...)
	if !strings.Contains(plain, "+++ b/a.txt\n") || !strings.Contains(plain, "+two\n") {
		t.Fatalf("the patch is\n%s", plain)
	}
	for _, set := range [][2]string{{"color.ui", "always"}, {"diff.mnemonicPrefix", "true"}, {"diff.noprefix", "true"}, {"diff.external", "false"}, {"diff.own.textconv", "wc -c"}} {
		git("config", set[0], set[1])
		if got := git(args...); got != plain {
			t.Errorf("with %s the patch is\n%s", set[0], got)
		}
		git("config", "--unset", set[0])
	}
}
