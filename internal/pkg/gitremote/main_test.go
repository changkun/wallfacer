// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitremote_test

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv"
)

// The tests push into repositories of their own.
func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }
