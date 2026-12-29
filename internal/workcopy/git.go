// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package workcopy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// git runs one command in dir with an input. What git said about a failure is in the error.
func git(ctx context.Context, dir, input string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir // and not -C: a setting for some folders can name them by a link, which git sees only so
	return read(ctx, cmd, input)
}

func read(ctx context.Context, cmd *exec.Cmd, input string) ([]byte, error) {
	var out bytes.Buffer
	err := finish(ctx, cmd, strings.NewReader(input), &out)
	return out.Bytes(), err
}

// finish runs a command of git to its end, from its input into its output.
func finish(ctx context.Context, cmd *exec.Cmd, input io.Reader, output io.Writer) error {
	var said bytes.Buffer
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, output, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return fmt.Errorf("git %s in %s: %w: %s", cmd.Args[1], cmd.Dir, err, strings.TrimSpace(said.String()))
	}
	return nil
}

func run(ctx context.Context, dir string, args ...string) error {
	_, err := git(ctx, dir, "", args...)
	return err
}

func output(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := git(ctx, dir, "", args...)
	return strings.TrimSpace(string(out)), err
}

// The refs are changed to the end, also when nobody waits for it any more: a git that is
// killed leaves its locks.

func setRef(ctx context.Context, dir, ref, commit string) error {
	return run(context.WithoutCancel(ctx), dir, "update-ref", ref, commit)
}

func deleteRef(ctx context.Context, dir, ref string) error {
	return run(context.WithoutCancel(ctx), dir, "update-ref", "-d", ref)
}

// updateRefs makes several changes of refs, or none of them.
func updateRefs(ctx context.Context, dir string, changes []string) error {
	if len(changes) == 0 {
		return nil
	}
	_, err := git(context.WithoutCancel(ctx), dir, strings.Join(changes, "\n")+"\n", "update-ref", "--stdin")
	return err
}

// missing returns those of the objects that a repository has neither itself nor borrowed.
func missing(ctx context.Context, dir string, objects []string) (map[string]bool, error) {
	gone := map[string]bool{}
	if len(objects) == 0 {
		return gone, nil
	}
	cmd := exec.CommandContext(ctx, "git", "cat-file", "--batch-check=%(objectname)")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1") // else a partial clone asks its remote for each
	out, err := read(ctx, cmd, strings.Join(objects, "\n")+"\n")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(out)) {
		if object, ok := strings.CutSuffix(strings.TrimSpace(line), " missing"); ok {
			gone[object] = true
		}
	}
	return gone, nil
}
