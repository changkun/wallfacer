// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mac

import (
	"bytes"
	"context"
	_ "embed" // for the script
	"errors"
	"fmt"
	"os/exec"
	"time"
)

//go:embed script.js
var script string

// Here returns what runs the script on this computer, or nil when it is no Mac.
func Here() Runner { return osascript }

func osascript(ctx context.Context, command string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", append([]string{"-l", "JavaScript", "-e", script, command}, args...)...)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return out, err
}
