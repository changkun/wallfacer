// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"flag"
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) {
	// Re-exec mode: when WALLFACER_FAKE_MODE is set, the test binary acts as a
	// fake agent instead of running tests. This replaces shell scripts that are
	// not portable to Windows.
	if mode := os.Getenv("WALLFACER_FAKE_MODE"); mode != "" {
		runFakeCmd(mode)
		return
	}
	previewtest.Run()
	flag.Parse()
	// Tests must never touch the user's real configuration: a runner built
	// without AgentsDir or FlowsDir creates ~/.wallfacer/agents and
	// ~/.wallfacer/flows. A re-executed fake command inherits the isolated
	// environment, so the branch above needs none of its own.
	os.Exit(testenv.RunIsolated(m))
}
