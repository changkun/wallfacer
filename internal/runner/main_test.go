// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"flag"
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/builtin"
	"latere.ai/x/wallfacer/internal/harness"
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
	// Wallfacer starts itself as its own agent. Here it is the test binary, see withBuiltIn.
	if len(os.Args) == 2 && os.Args[1] == harness.BuiltInCommand {
		os.Exit(builtin.Main(context.Background(), os.Stdin, os.Stdout, os.Stderr, os.Environ()))
	}
	previewtest.Run()
	flag.Parse()
	// Tests must never touch what the person has. A re-executed fake command inherits the
	// isolated environment, so the branch above needs none of its own.
	os.Exit(testenv.RunIsolated(m))
}
