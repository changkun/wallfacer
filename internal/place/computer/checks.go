// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/shell"
	"latere.ai/x/wallfacer/internal/place"
)

// Check implements [place.Checks].
func (computer) Check(ctx context.Context, hook hooks.Hook, on hooks.Work, out io.Writer) (hooks.Outcome, error) {
	dir, err := folderIn(on.Copy, hook.Within)
	if err != nil {
		return hooks.Impossible, err
	}
	file, err := fromHome(hook.Variables)
	if err != nil {
		return hooks.Impossible, err
	}
	given, err := variablesIn(file)
	if err != nil {
		return hooks.Impossible, fmt.Errorf("the environment file cannot be read: %w", err)
	}
	// A question of git for a password would wait for ever, because nobody sees it.
	env := slices.Concat(shell.Environment(), []string{"GIT_TERMINAL_PROMPT=0"}, on.Variables())
	open := newHider(out, secretsOf(env, given))
	err = exited(shell.Serve(ctx, dir, hook.Line(), with(env, given), ansi.NewPlainWriter(open)))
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

// fromHome returns the path of a file of the person, which can begin with their home directory.
func fromHome(path string) (string, error) {
	in, ok := strings.CutPrefix(filepath.ToSlash(path), "~/")
	if !ok {
		return path, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, filepath.FromSlash(in)), err
}

// cannotRun reports whether how a command line has ended says nothing of the work: there is no such
// program, or its output was not read to the end. On Windows cmd ends the same way as a command that
// fails, so there it has failed.
func cannotRun(err error) bool {
	exit, ran := errors.AsType[*place.Exited](err)
	return !ran || slices.Contains([]int{0, 126, 127}, exit.Code)
}
