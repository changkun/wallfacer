// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isFull reports whether nothing more fits on the disk.
func isFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

// isBusy reports whether another program has a file for itself. For one that is being deleted
// Windows says that access is denied, as it does for one that the person may not read.
func isBusy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
