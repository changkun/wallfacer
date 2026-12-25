// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"context"
	"os/exec"
)

// systemCommand is the command that shows a notice. The texts are arguments and not
// part of the script, because others wrote them.
func systemCommand(ctx context.Context, n Notice) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, "osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run",
		"--", n.Title, n.Text), nil
}
