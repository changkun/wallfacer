// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/windows"
)

// isFull reports whether nothing more fits on the disk.
func isFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

// isRefused reports whether a file is there and cannot be opened, because it is not allowed
// or because another program has it for itself.
func isRefused(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
