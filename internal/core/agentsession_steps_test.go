// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"testing"

	"latere.ai/x/wallfacer/internal/agentsession"
)

// TestChatStep_EveryCommandIsCarriedOut checks that a command without instructions for an
// agent is one that Wallfacer carries out.
func TestChatStep_EveryCommandIsCarriedOut(t *testing.T) {
	t.Parallel()
	registry := agentsession.NewCommandRegistry()
	for _, c := range registry.Commands() {
		if _, asked := registry.Expand("/"+c.Name, "specs/local/dark-mode.md", nil); !asked && chatSteps[c.Name] == nil {
			t.Errorf("nobody carries out /%s", c.Name)
		}
	}
}
