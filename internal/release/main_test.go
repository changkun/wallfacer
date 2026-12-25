// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release_test

import (
	"os"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv"
)

// The tests commit, tag and push in repositories of their own.
func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }
