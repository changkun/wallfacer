// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package preview_test

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/preview/previewtest"
	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) {
	previewtest.Run()
	os.Exit(testenv.RunIsolated(m))
}

func app(words ...string) string { return previewtest.App(words...) }
