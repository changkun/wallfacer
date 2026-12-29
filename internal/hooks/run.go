// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// Outcome is how a run of a hook has ended.
//
//ts:export HookOutcome
type Outcome string

// The ends of a run.
const (
	Passed Outcome = "passed"
	Failed Outcome = "failed"
	// Impossible is a command that is not there or takes too long. It says nothing about the
	// work, so an agent that heard of it would change good code.
	Impossible Outcome = "impossible"
	Stopped    Outcome = "stopped" // by a person, or because the server ended
)

// Work is what a hook runs on.
type Work struct {
	Task   string // its ID
	Moment Moment
	Folder string // the repository, or another folder of the person
	Copy   string // that of the task, in which the command runs
	Base   string // the commit that the work is on, or empty
	Commit string // the last one of the work, or empty
	// Version is that of a release, or empty.
	Version string
}

// Exec runs the command of the hook on the work and writes what it prints to out, without
// colors. The error says why the hook has not passed. The end of ctx stops the command with
// everything that it started. The caller gives ctx the limit of the hook as its deadline; any
// other end is one that somebody wanted. No secret is in what is written to out, as far as the
// command prints it as it is.
func (h Hook) Exec(ctx context.Context, on Work, out io.Writer) (Outcome, error) {
	dir := filepath.Join(on.Copy, filepath.FromSlash(h.Within))
	if _, err := os.Stat(dir); err != nil { // the shell would not say that it is the folder
		return Impossible, err
	}
	given, err := h.given()
	if err != nil {
		return Impossible, err
	}
	env := on.environment()
	open := newHider(out, secretsOf(env, given))
	for name, value := range given {
		env = append(env, name+"="+value)
	}
	err = shell.Serve(ctx, dir, h.Line(), env, ansi.NewPlainWriter(open))
	if last := open.close(); err == nil {
		err = last
	}
	switch {
	case err == nil:
		return Passed, nil
	case errors.Is(ctx.Err(), context.Canceled):
		return Stopped, err
	case ctx.Err() != nil || cannotRun(err):
		return Impossible, err
	}
	return Failed, err
}

// given returns the variables of the file that the hook has for them.
func (h Hook) given() (map[string]string, error) {
	path := h.Variables
	if path == "" {
		return nil, nil
	}
	if in, ok := strings.CutPrefix(filepath.ToSlash(path), "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, filepath.FromSlash(in))
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the environment file cannot be read: %w", err)
	}
	return dotenv.Parse(content), nil
}

// environment returns the variables for a command. A question of git for a password would
// wait for ever, because nobody sees it.
func (w Work) environment() []string {
	env := append(shell.Environment(), "GIT_TERMINAL_PROMPT=0",
		"WALLFACER_MOMENT="+string(w.Moment), "WALLFACER_TASK="+w.Task, "WALLFACER_FOLDER="+w.Folder)
	if w.Base != "" {
		env = append(env, "WALLFACER_BASE="+w.Base)
	}
	if w.Commit != "" {
		env = append(env, "WALLFACER_COMMIT="+w.Commit)
	}
	if w.Version != "" {
		env = append(env, "WALLFACER_VERSION="+w.Version)
	}
	return env
}

// cannotRun reports whether a command line failed without having run, because there is no
// such program. On Windows cmd ends the same way as a command that fails, so there it has
// failed.
func cannotRun(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return !ok || exit.ExitCode() == 126 || exit.ExitCode() == 127
}
