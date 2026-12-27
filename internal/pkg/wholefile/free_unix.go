// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package wholefile

// WhenFree does something with a file. Whoever uses it keeps nobody from that.
func WhenFree[T any](_ <-chan struct{}, do func() (T, error)) (T, error) { return do() }

// toRead and toWrite have nothing to keep apart.
func toRead(string) (done func())  { return func() {} }
func toWrite(string) (done func()) { return func() {} }
