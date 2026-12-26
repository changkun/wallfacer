// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package diskfull

import "golang.org/x/sys/unix"

var reasons = []error{unix.ENOSPC, unix.EDQUOT}
