// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph

import (
	"latere.ai/x/topos"

	"latere.ai/x/wallfacer/internal/flow"
)

// Test-only views of the topos seam so external tests can assert the
// ModelConfig and flow to topos.Options mapping without running a model.

func ModelOptions(c ModelConfig) (topos.ModelOptions, error) { return modelOptions(c) }

func RunOptions(sessionID string, c ModelConfig, f flow.Flow) (topos.Options, error) {
	return runOptions(sessionID, c, f)
}
