// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envvar_test

import (
	"strconv"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/envvar"
)

func TestOr(t *testing.T) {
	const name = "WALLFACER_TEST_OF_ENVVAR"
	for text, want := range map[string]int{"": 5, "0": 0, "-3": -3, "12": 12, "twelve": 5, "12s": 5} {
		t.Setenv(name, text)
		if got := envvar.Or(name, 5, strconv.Atoi); got != want {
			t.Errorf("%q is %d, want %d", text, got, want)
		}
	}
	if got := envvar.Or(name+"_NOT_SET", 5, strconv.Atoi); got != 5 {
		t.Errorf("a variable that is not set is %d", got)
	}
}
