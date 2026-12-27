// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package wholefile

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

// isBusy reports whether somebody has a file for themselves. For one that is being deleted, or
// that is read while it should be replaced, Windows says that access is denied, as it does for
// one that the person may not use.
func isBusy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

// patience is how long a file that somebody has for themselves is waited for. The server has
// one as long as it reads or deletes it, and a virus scanner for some seconds.
const patience = 5 * time.Second

// WhenFree does something with a file as soon as nobody has it for themselves, and tries no
// more once stop is closed.
func WhenFree[T any](stop <-chan struct{}, do func() (T, error)) (T, error) {
	pause := time.Millisecond
	for began := time.Now(); ; pause = min(2*pause, patience/100) {
		done, err := do()
		if !isBusy(err) || time.Since(began) > patience {
			return done, err
		}
		select {
		case <-stop:
			return done, err
		case <-time.After(pause):
		}
	}
}
