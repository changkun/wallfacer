// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"os"
	"os/signal"
	"syscall"
)

// shutdownSignals returns what ends the server in good order: SIGTERM of a service manager,
// Ctrl-C, and SIGHUP, which comes when the terminal is closed. On Windows, Go makes a SIGTERM
// of a closed terminal. A server that was started to outlive its terminal, with nohup, ignores
// SIGHUP, and to listen for it would undo that.
func shutdownSignals() []os.Signal {
	signals := []os.Signal{syscall.SIGTERM, os.Interrupt}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	return signals
}
