// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

// canRun returns nil when agents can run on what somebody chose for a task and for its
// activities, and otherwise what is missing. No choice can always run: the settings then
// decide when the task starts.
func (h *Handler) canRun(chosen harness.Choice, byActivity map[store.SandboxActivity]harness.ID) error {
	computer := h.runner.Computer()
	var missing error
	if !chosen.IsZero() {
		_, missing = computer.For(chosen, harness.Need{Works: true})
	}
	for _, id := range byActivity {
		missing = cmp.Or(missing, computer.Ready(id))
	}
	return missing
}
