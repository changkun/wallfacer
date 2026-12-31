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

// surviveClosedOutput keeps the process alive when nobody reads its log any more, as when tee
// has ended in "wallfacer run | tee log". Go ends a program whose write to stdout or stderr
// meets a broken pipe, unless it listens for SIGPIPE; then only the write fails. Nothing takes
// this back, since the last line is written when all else has ended. The signal is not ignored,
// because the agents and their shells would inherit that.
func surviveClosedOutput() {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
}
