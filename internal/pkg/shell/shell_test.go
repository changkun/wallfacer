// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shell_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/shell"
)

func TestRunUsesTheFolderAndReturnsTheOutput(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "here.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	list := "ls"
	if runtime.GOOS == "windows" {
		list = "dir /b"
	}
	out, err := shell.Run(t.Context(), dir, list+" && echo done")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(out); len(got) != 2 || got[0] != "here.txt" || got[1] != "done" {
		t.Errorf("output = %q", out)
	}
}

// Quotes group words, and are not part of them.
func TestRunKeepsWhatIsQuotedTogether(t *testing.T) {
	for line, want := range map[string]string{
		`git -c user.name="A B" config user.name`:        "A B",
		`"git" -c user.name="A B" config user.name`:      "A B",
		`git -c user.name="A B" config "user.name"`:      "A B",
		`"git" -c user.name="A && B" config "user.name"`: "A && B",
	} {
		if out, err := shell.Run(t.Context(), t.TempDir(), line); err != nil || out != want {
			t.Errorf("%s: %q, %v, want %q", line, out, err, want)
		}
	}
}

func TestRunKeepsTheOutputOfAFailure(t *testing.T) {
	out, err := shell.Run(t.Context(), t.TempDir(), "echo wrong 1>&2 && exit 3")
	if err == nil {
		t.Error("a command that ended with 3 succeeded")
	}
	if out != "wrong" {
		t.Errorf("output = %q", out)
	}
}

func TestRunKeepsTheEndOfALongOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the line is written for sh")
	}
	out, err := shell.Run(t.Context(), t.TempDir(), `echo first; i=0; while [ $i -lt 30000 ]; do echo "日本語"; i=$((i+1)); done; echo last`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > shell.OutputLimit || !strings.HasSuffix(out, "last") || strings.Contains(out, "first") {
		t.Errorf("kept %d bytes that end with %q", len(out), out[max(0, len(out)-20):])
	}
	if strings.ContainsRune(out, '�') {
		t.Error("the output begins in the middle of a character")
	}
}

func TestRunStopsWhatTheCommandStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the line is written for sh")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	begin := time.Now()
	// The child holds the output open, so Run ends early only if it is stopped too.
	_, err := shell.Run(ctx, t.TempDir(), "sleep 300 & sleep 300")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
	if took := time.Since(begin); took > 4*time.Second {
		t.Errorf("took %v", took)
	}
}
