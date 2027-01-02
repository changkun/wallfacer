// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/dotenv"
	"latere.ai/x/wallfacer/internal/pkg/shell"
)

// Check implements [place.Checks].
func (computer) Check(ctx context.Context, hook hooks.Hook, on hooks.Work, out io.Writer) (hooks.Outcome, error) {
	dir := filepath.Join(on.Copy, filepath.FromSlash(hook.Within))
	if _, err := os.Stat(dir); err != nil { // the shell would not say that it is the folder
		return hooks.Impossible, err
	}
	given, err := variablesIn(hook.Variables)
	if err != nil {
		return hooks.Impossible, err
	}
	// A question of git for a password would wait for ever, because nobody sees it.
	env := slices.Concat(shell.Environment(), []string{"GIT_TERMINAL_PROMPT=0"}, on.Variables())
	open := newHider(out, secretsOf(env, given))
	for name, value := range given {
		env = append(env, name+"="+value)
	}
	err = shell.Serve(ctx, dir, hook.Line(), env, ansi.NewPlainWriter(open))
	if last := open.close(); err == nil {
		err = last
	}
	switch {
	case err == nil:
		return hooks.Passed, nil
	case errors.Is(ctx.Err(), context.Canceled):
		return hooks.Stopped, err
	case ctx.Err() != nil || cannotRun(err):
		return hooks.Impossible, err
	}
	return hooks.Failed, err
}

// variablesIn returns the variables of a file of the person, and none without a path.
func variablesIn(path string) (map[string]string, error) {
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

// cannotRun reports whether a command line failed without having run, because there is no
// such program. On Windows cmd ends the same way as a command that fails, so there it has
// failed.
func cannotRun(err error) bool {
	exit, ok := errors.AsType[*exec.ExitError](err)
	return !ok || exit.ExitCode() == 126 || exit.ExitCode() == 127
}
