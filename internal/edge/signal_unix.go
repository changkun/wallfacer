// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package edge

import (
	"os"
	"syscall"
)

// shutdownSignals lists the OS signals that trigger a graceful server shutdown.
// On Unix, both SIGTERM (sent by service managers) and SIGINT (Ctrl-C) are handled.
var shutdownSignals = []os.Signal{syscall.SIGTERM, os.Interrupt}
