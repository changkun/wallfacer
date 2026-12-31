// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package optional_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/optional"
)

func TestValue(t *testing.T) {
	if got := optional.Value(new("text")); got != "text" {
		t.Errorf("Value of a pointer to %q = %q", "text", got)
	}
	if got := optional.Value[int](nil); got != 0 {
		t.Errorf("Value(nil) = %d, want 0", got)
	}
}
