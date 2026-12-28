// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
)

// The path of every program is a setting that the server may write.
func TestKnownKeysNameEveryProgram(t *testing.T) {
	for _, id := range harness.All() {
		h, _ := harness.Lookup(id)
		if setting := h.Program().Setting; setting != "" && !slices.Contains(knownKeys, setting) {
			t.Errorf("knownKeys lacks %s of %s", setting, id)
		}
	}
}
