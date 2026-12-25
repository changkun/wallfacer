// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"context"
	"errors"
	"os/exec"
)

// systemCommand says that there is none: Windows shows messages only for programs
// that were installed.
func systemCommand(context.Context, Notice) (*exec.Cmd, error) {
	return nil, errors.New("windows has no command that shows a message")
}
