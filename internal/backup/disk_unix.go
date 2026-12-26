// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package backup

import (
	"context"
	"errors"

	"golang.org/x/sys/unix"
)

// isFull reports whether nothing more fits on the disk, or in the share of the person.
func isFull(err error) bool { return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) }

// whenFree looks at a file. Another program that uses it keeps nobody from that.
func whenFree[T any](_ context.Context, look func(string) (T, error), file string) (T, error) {
	return look(file)
}
