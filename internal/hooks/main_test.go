// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks_test

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }
