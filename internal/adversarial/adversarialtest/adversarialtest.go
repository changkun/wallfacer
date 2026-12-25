// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package adversarialtest helps tests that depend on whether reviews run on
// this system.
package adversarialtest

import (
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial"
)

// runsHere is what the system can do, whatever a test sets later.
var runsHere = adversarial.Supported.Load()

// NeedEngine skips t on a system where the engine of the reviews does not run.
func NeedEngine(t *testing.T) {
	t.Helper()
	if !runsHere {
		t.Skip("the engine of the reviews does not run on this system")
	}
}

// SetSupported lets the server believe until the end of t that reviews are
// supported, or that they are not.
func SetSupported(t *testing.T, supported bool) {
	t.Helper()
	before := adversarial.Supported.Swap(supported)
	t.Cleanup(func() { adversarial.Supported.Store(before) })
}
