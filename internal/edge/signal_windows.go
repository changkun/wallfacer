// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build windows

package edge

import "os"

// shutdownSignals lists the OS signals that trigger a graceful server shutdown.
// On Windows, only SIGINT (Ctrl-C) is supported; SIGTERM is not available.
var shutdownSignals = []os.Signal{os.Interrupt}
