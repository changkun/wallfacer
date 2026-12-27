// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package money_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/money"
)

func TestDollars(t *testing.T) {
	for amount, want := range map[float64]string{0: "$0.00", 0.0042: "$0.0042", 0.01: "$0.01", 3.1: "$3.10", 1200: "$1200.00"} {
		if got := money.Dollars(amount); got != want {
			t.Errorf("%v is written %q, want %q", amount, got, want)
		}
	}
}
