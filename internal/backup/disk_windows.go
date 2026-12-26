// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package backup

import (
	"context"
	"errors"
	"time"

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

// patience is how long a file that another program has for itself is waited for. The server
// has one as long as it deletes it, and a virus scanner for some seconds.
const patience = 5 * time.Second

// whenFree looks at a file as soon as no other program has it for itself.
func whenFree[T any](ctx context.Context, look func(string) (T, error), file string) (T, error) {
	for began := time.Now(); ; {
		seen, err := look(file)
		if !isBusy(err) || time.Since(began) > patience {
			return seen, err
		}
		select {
		case <-ctx.Done():
			return seen, ctx.Err()
		case <-time.After(patience / 100):
		}
	}
}
