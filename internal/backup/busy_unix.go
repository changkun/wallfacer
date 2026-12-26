// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package backup

import "context"

// whenFree looks at a file. Another program that uses it keeps nobody from that.
func whenFree[T any](_ context.Context, look func(string) (T, error), file string) (T, error) {
	return look(file)
}
