// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !darwin

package mac

import (
	"context"
	"errors"
)

// Here reports whether this computer is a Mac.
const Here = false

// Run says that there is nothing to run.
func Run(context.Context, string, ...string) ([]byte, error) {
	return nil, errors.New("this computer is no Mac")
}
