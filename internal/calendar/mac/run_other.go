// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !darwin

package mac

// Here returns what runs the script on this computer, or nil when it is no Mac.
func Here() Runner { return nil }
