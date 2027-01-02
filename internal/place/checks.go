// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import (
	"context"
	"io"

	"latere.ai/x/wallfacer/internal/hooks"
)

// Checks are commands of a project that run on its code.
type Checks interface {
	// Check runs the command of a hook on work and writes what it prints to out, as it comes and
	// without colors. None of the secrets that the command gets is in there, as far as it prints them as
	// they are. The end of ctx stops the command with everything that it has started. The deadline of
	// ctx is the limit of the hook, and any other end is one that somebody wanted.
	//
	// The error says why the hook has not passed.
	Check(ctx context.Context, hook hooks.Hook, on hooks.Work, out io.Writer) (hooks.Outcome, error)
}
