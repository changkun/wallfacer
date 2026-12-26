// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package backup

import (
	"errors"

	"golang.org/x/sys/unix"
)

// isFull reports whether nothing more fits on the disk, or in the share of the person.
func isFull(err error) bool { return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) }

// isBusy reports whether another program has a file for itself, which keeps nobody here from
// reading it.
func isBusy(error) bool { return false }
