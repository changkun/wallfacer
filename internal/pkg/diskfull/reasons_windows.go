// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package diskfull

import "golang.org/x/sys/windows"

var reasons = []error{windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL}
