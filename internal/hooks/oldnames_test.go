// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
)

// Hooks are newer than the present name, so there is nobody who uses the old one in them.
func TestAHookGetsOnlyPresentNames(t *testing.T) {
	how, said, err := run(t, t.Context(), hooks.Hook{}, `env | grep -c '^WALLFACER_'; env | grep -c '^NEUTRON_'`)
	if how != hooks.Passed || err != nil || said != "0\n5" {
		t.Errorf("%s, %v: %q", how, err, said)
	}
}
