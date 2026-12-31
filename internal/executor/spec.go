// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import "latere.ai/x/wallfacer/internal/harness"

// Spec is an agent to start: the harness whose program runs, what it is asked, and what
// the process gets beside that.
type Spec struct {
	Harness harness.ID
	harness.Request

	Name    string            // of the process
	Labels  map[string]string // say what it is for, as the task in wallfacer.task.id
	EnvFile string            // a settings file whose values it gets as variables
	Env     map[string]string // more variables, which win over those of the settings
	// Settings are what it gets in the place of those of a file.
	Settings map[string]string
}
