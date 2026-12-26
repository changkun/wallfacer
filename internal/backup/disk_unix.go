// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package backup

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/unix"
)

// isFull reports whether nothing more fits on the disk, or in the share of the person.
func isFull(err error) bool { return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) }

// isRefused reports whether a file is there and cannot be opened.
func isRefused(err error) bool { return errors.Is(err, fs.ErrPermission) }
