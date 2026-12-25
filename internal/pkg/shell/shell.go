// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package shell runs a command line that a person wrote in the settings, such as
// `make check`, as their terminal would.
package shell

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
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
	name, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		name, flag = "cmd", "/C"
	}
	cmd := exec.CommandContext(ctx, name, flag, line)
	cmd.Dir = dir
	procgroup.Configure(cmd)
	// Something that left the group could hold the output open for ever.
	cmd.WaitDelay = 5 * time.Second
	var out tail
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	if ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	return out.String(), err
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
