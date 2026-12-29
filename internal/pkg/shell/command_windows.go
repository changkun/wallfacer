// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shell

import (
	"context"
	"os/exec"
	"syscall"
)

// plain has the signs beside letters and digits that a shell takes as they are.
const plain = `_-./:=@+,\`

// No name of a file has a quote in it here.
func quote(text string) string { return `"` + text + `"` }

// command gives the line to cmd as it was written. As an argument its quotes would be
// escaped with backslashes, which cmd does not know: it only takes off the first quote
// and the last one, and /S has it do so in any case.
func command(ctx context.Context, line string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + line + `"`}
	return cmd
}
