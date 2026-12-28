// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentgraph

import (
	"latere.ai/x/topos"
)

// Test-only views of the topos seam so external tests can assert the
// mapping of a ModelConfig without running a model.

func ModelOptions(c ModelConfig) (topos.ModelOptions, error) { return modelOptions(c) }
