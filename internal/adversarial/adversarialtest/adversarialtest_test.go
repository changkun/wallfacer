// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarialtest

import (
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial"
)

func TestNeedEngineSkipsWhereReviewsDoNotRun(t *testing.T) {
	before := runsHere
	t.Cleanup(func() { runsHere = before })

	for _, runs := range []bool{true, false} {
		runsHere = runs
		var went bool
		t.Run("the test that needs it", func(t *testing.T) {
			NeedEngine(t)
			went = true
		})
		if went != runs {
			t.Errorf("reviews run here: %v, the test went on: %v", runs, went)
		}
	}
}

func TestSetSupportedLastsUntilTheTestEnds(t *testing.T) {
	before := adversarial.Supported.Load()
	t.Run("the test that sets it", func(t *testing.T) {
		SetSupported(t, !before)
		if adversarial.Supported.Load() == before {
			t.Error("the value was not set")
		}
	})
	if adversarial.Supported.Load() != before {
		t.Error("the value was not put back")
	}
}
