// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv"
)

// TestMain runs the tests with an isolated home and the agent CLIs hidden from
// PATH. The proposer resolves the claude CLI from PATH, so a debate that
// reached it here would otherwise start the real one.
func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }
