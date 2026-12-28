// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitrun_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

func TestRun(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a\n")
	if out, said, err := gitrun.Run(t.Context(), repo, "show", "HEAD:a.txt"); out != "a\n" || said != "" || err != nil {
		t.Errorf("it is %q, %q, %v", out, said, err)
	}
	_, said, err := gitrun.Run(t.Context(), repo, "checkout", "nowhere")
	if err == nil || !strings.Contains(said, "nowhere") || !strings.Contains(err.Error(), "git checkout: exit status 1: "+said) {
		t.Errorf("git says %q, and the error is %v", said, err)
	}
}

// A git that is killed leaves its locks, and then the person cannot work in the folder.
func TestRun_LeavesNoLockWhenItHasToEnd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no program can be asked to end there")
	}
	repo := testrepo.New(t, "a.txt", "a\n")
	started := filepath.Join(t.TempDir(), "started")
	hook := "#!/bin/sh\n: > '" + started + "'\nexec sleep 1000\n"
	if err := errors.Join(
		os.WriteFile(filepath.Join(repo, "a.txt"), []byte("b\n"), 0o644),
		os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o755),
		os.WriteFile(filepath.Join(repo, ".git", "hooks", "pre-commit"), []byte(hook), 0o755),
	); err != nil {
		t.Fatal(err)
	}
	enough := errors.New("enough")
	ctx, end := context.WithCancelCause(t.Context())
	ended := make(chan error, 1)
	go func() {
		_, _, err := gitrun.Run(ctx, repo, "commit", "-a", "-m", "b")
		ended <- err
	}()
	lock := filepath.Join(repo, ".git", "index.lock")
	testwait.Until(t, func() bool { _, err := os.Stat(started); return err == nil }, "the hook runs")
	if _, err := os.Stat(lock); err != nil {
		t.Fatalf("git has no lock while it commits: %v", err)
	}
	end(enough)
	if err := <-ended; !errors.Is(err, enough) {
		t.Errorf("the error is %v", err)
	}
	if _, err := os.Stat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lock is still there: %v", err)
	}
}
