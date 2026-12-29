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
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// There is nobody at a terminal who could type a password, and the answers of
	// git are read by the callers.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C")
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

// SaidNo reports whether git answered a question with no, which is the exit code 1.
func SaidNo(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return ok && exit.ExitCode() == 1
}
