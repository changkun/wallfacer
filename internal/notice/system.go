// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"os/exec"
	"runtime"
	"time"

	"latere.ai/x/wallfacer/internal/product"
)

const (
	// program shows a message on the desktops of Linux and the BSDs.
	program = "notify-send"
	// programTakes is how long it may take to do so.
	programTakes = 10 * time.Second
)

// System returns how this computer shows a notice, as the other programs on it show
// theirs, or nil when it cannot. macOS and Windows take messages only from installed apps:
// one that a script shows there has the name and the icon of the program that runs the
// script, and a press on it opens that program.
func System() func(context.Context, Notice) error {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return nil
	}
	if _, err := exec.LookPath(program); err != nil {
		return nil
	}
	return showOnDesktop
}

// showOnDesktop gives the texts as arguments and not as part of a script, because others
// wrote them. Desktops read the second as markup, in which it could have a picture that is
// loaded from elsewhere.
func showOnDesktop(ctx context.Context, n Notice) error {
	ctx, cancel := context.WithTimeout(ctx, programTakes)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "--app-name="+product.Name, "--", n.Title, html.EscapeString(n.Text))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", program, err, bytes.TrimSpace(out))
	}
	return nil
}
