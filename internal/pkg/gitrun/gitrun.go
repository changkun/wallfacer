// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package gitrun runs a command of git that can take long or that changes a repository of a
// person: nobody is asked for a password, and git removes its locks when it has to end early.
package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

// grace is how long git has to end after it is asked.
const grace = 5 * time.Second

// Run runs one command in dir and returns what it wrote, without the space around what is meant
// for people. What git said about a failure is in the error. The end of ctx asks the command to
// end, and Run returns when it has.
func Run(ctx context.Context, dir string, args ...string) (stdout, said string, err error) {
	return run(ctx, dir, args)
}

// RunUnseen is [Run] for a command that nobody has asked for. The programs that show a window for a
// password, or for a host that is not known yet, are not started either: one would come up out of
// nowhere. A command that needs an answer fails.
func RunUnseen(ctx context.Context, dir string, args ...string) (stdout, said string, err error) {
	return run(ctx, dir, args, "GIT_ASKPASS=false", "SSH_ASKPASS=false", "SSH_ASKPASS_REQUIRE=force")
}

func run(ctx context.Context, dir string, args []string, env ...string) (stdout, said string, err error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// There is nobody at a terminal who could type a password, and the answers of
	// git are read by the callers.
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C"), env...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err = procgroup.RunAsked(cmd, grace)
	said = strings.TrimSpace(errs.String())
	switch {
	case err == nil:
	case ctx.Err() != nil:
		err = fmt.Errorf("git %s: %w", args[0], context.Cause(ctx))
	default:
		err = fmt.Errorf("git %s: %w: %s", args[0], err, said)
	}
	return out.String(), said, err
}

// SaidNo reports whether git answered a question with no, which is the exit code 1. On Windows that is
// also the one of a git that was killed because ctx has ended, and then nothing was answered.
func SaidNo(ctx context.Context, err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return ok && exit.ExitCode() == 1 && ctx.Err() == nil
}
