// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package envvar reads settings that are variables of the environment.
package envvar

import "os"

// Or returns what parse makes of a variable, and otherwise when it is not set, is empty or cannot be
// parsed.
func Or[T any](name string, otherwise T, parse func(string) (T, error)) T {
	text := os.Getenv(name)
	if text == "" {
		return otherwise
	}
	value, err := parse(text)
	if err != nil {
		return otherwise
	}
	return value
}
