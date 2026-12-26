// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/testenv"
)

// TestMain points HOME and the per-user config, data and cache directories at
// a temporary directory: tests must never touch the user's real sign-in or
// configuration, and the runners built here create ~/.wallfacer/agents and
// ~/.wallfacer/flows and spawn agent CLIs and shells that write under HOME.
//
// Reviews count as supported on every system: most tests of them stand in for
// the engine, and the others say that they need it.
func TestMain(m *testing.M) {
	previewtest.Run()
	adversarial.Supported.Store(true)
	os.Exit(testenv.RunIsolated(m))
}
