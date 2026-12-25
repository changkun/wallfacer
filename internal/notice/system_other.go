// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !darwin && !windows

package notice

import (
	"context"
	"html"
	"os/exec"
)

// systemCommand is the command of the desktop that shows a notice. Desktops read the
// text as markup, in which others who wrote it could put a picture that is loaded.
func systemCommand(ctx context.Context, n Notice) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, "notify-send", "--app-name=Wallfacer", "--", n.Title, html.EscapeString(n.Text)), nil
}
