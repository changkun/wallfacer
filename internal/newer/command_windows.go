// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package newer

// updateCommand returns no command: the installer needs a shell that Windows does not have.
func updateCommand(string) string { return "" }
