// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

// Keeper keeps one secret of an account, such as its address or its connection.
type Keeper interface {
	Load() (string, error) // "" when there is none
	Save(value string) error
	Delete() error
}
