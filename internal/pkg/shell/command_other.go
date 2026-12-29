// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package shell

import (
	"context"
	"os/exec"
	"strings"
)

// plain has the signs beside letters and digits that a shell takes as they are.
const plain = "_-./:=@%+,"

func quote(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }

func command(ctx context.Context, line string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", line)
}
