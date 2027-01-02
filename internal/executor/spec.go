// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import "latere.ai/x/wallfacer/internal/harness"

// Spec is an agent to start: the harness whose program runs, what it is asked, and what
// the process gets beside that.
type Spec struct {
	Harness harness.ID
	harness.Request

	Name string            // of the process
	Task string            // that it works on, if any
	Env  map[string]string // variables that win over those of the settings
	// Settings are what it gets as variables in the place of those of the computer. nil stands for
	// these.
	Settings map[string]string
}
