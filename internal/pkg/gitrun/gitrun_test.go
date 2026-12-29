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

// The person has a program that shows a window for a password. Nobody has pressed anything when git
// runs unseen, so it does not come up.
func TestRunUnseen_AsksNobody(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program that asks is written for sh")
	}
	repo := testrepo.New(t, "a.txt", "a\n")
	asked := filepath.Join(t.TempDir(), "asked")
	program := filepath.Join(t.TempDir(), "askpass")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n: > '"+asked+"'\necho secret\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_ASKPASS", program)
	needsPassword := []string{
		"-c", `alias.sign-in=!printf 'protocol=https\nhost=example.com\n\n' | git credential fill`, "sign-in",
	}
	if out, _, err := gitrun.RunUnseen(t.Context(), repo, needsPassword...); err == nil {
		t.Errorf("git has a password from somewhere: %q", out)
	}
	if _, err := os.Stat(asked); err == nil {
		t.Error("the person was asked")
	}
	if out, _, err := gitrun.RunUnseen(t.Context(), repo, "-c", `alias.ssh=!echo "$SSH_ASKPASS $SSH_ASKPASS_REQUIRE"`, "ssh"); err != nil || out != "false force\n" {
		t.Errorf("ssh is given %q, %v", out, err)
	}
	if _, _, err := gitrun.Run(t.Context(), repo, needsPassword...); err != nil {
		t.Fatalf("the program is not one that git would ask: %v", err)
	}
	if _, err := os.Stat(asked); err != nil {
		t.Error("a command that the person has asked for does not ask either")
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
