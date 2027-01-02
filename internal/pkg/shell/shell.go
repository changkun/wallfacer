// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package shell runs a command line that a person wrote in the settings, such as
// `make check`, as their terminal would. It has the variables of [Environment].
package shell

import (
	"context"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

// OutputLimit is how much of the output is kept, in bytes. The end is kept,
// because that is where a build says what failed.
const OutputLimit = 64 << 10

// Run runs line in dir and returns the end of what it printed, also when it
// fails. The command has no input. The end of ctx stops it together with
// everything that it started.
func Run(ctx context.Context, dir, line string) (output string, err error) {
	var out tail
	err = procgroup.Run(prepare(ctx, dir, line, &out))
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return out.String(), err
}

// Print runs line in dir and writes what it prints to out, and to said what it has to say
// about it, which is its second output. The command has no input. The end of ctx stops it
// together with everything that it started.
func Print(ctx context.Context, dir, line string, out, said io.Writer) error {
	cmd := prepare(ctx, dir, line, out)
	cmd.Stderr = said
	err := procgroup.Run(cmd)
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return err
}

// Serve runs line in dir with the variables env, and no others, until it ends by itself or ctx does, and
// writes what it prints to out. At the end of ctx the command and what it started are
// asked to end, which gives them the time to put things away, and are stopped after
// farewell. Nothing that the command started goes on after Serve has returned.
func Serve(ctx context.Context, dir, line string, env []string, out io.Writer) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	running, stop := context.WithCancel(context.WithoutCancel(ctx))
	defer stop()
	cmd := prepare(running, dir, line, out)
	cmd.Env = env
	group, err := procgroup.Start(cmd)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() {
		if err := group.Signal(syscall.SIGTERM); err != nil {
			stop() // Windows cannot ask
			return
		}
		time.AfterFunc(farewell, stop)
	})()
	err = cmd.Wait()
	_ = group.Kill() // fails when nothing is left
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// Environment returns the variables for a command of a person: those of this process without
// the settings of Wallfacer, which are not for the command, and without colors.
func Environment() []string {
	env := slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "WALLFACER_") })
	return WithoutCaches(append(env, "NO_COLOR=1"))
}

// WithoutCaches has Python write no compiled files beside the sources. In a repository that
// does not ignore them they would become part of a change, and be in the way of the next merge.
// The other usual tools keep their caches out of git by themselves. What the person has set
// stays.
func WithoutCaches(env []string) []string {
	const variable = "PYTHONDONTWRITEBYTECODE="
	if slices.ContainsFunc(env, func(v string) bool { return strings.HasPrefix(v, variable) }) {
		return env
	}
	return append(env, variable+"1")
}

// farewell is how long a command keeps its output open after it has ended or was asked to.
// Something that left its group could do so for ever.
const farewell = 5 * time.Second

func prepare(ctx context.Context, dir, line string, out io.Writer) *exec.Cmd {
	cmd := command(ctx, line)
	cmd.Dir, cmd.Env = dir, Environment()
	cmd.WaitDelay = farewell
	cmd.Stdout, cmd.Stderr = out, out
	return cmd
}

// tail keeps the last OutputLimit bytes that are written to it.
type tail struct{ kept []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if len(t.kept) > 2*OutputLimit {
		t.kept = append(t.kept[:0], t.kept[len(t.kept)-OutputLimit:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	kept := t.kept[max(0, len(t.kept)-OutputLimit):]
	return strings.TrimSpace(strings.ToValidUTF8(string(kept), ""))
}
