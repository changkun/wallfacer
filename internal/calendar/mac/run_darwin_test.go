// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mac_test

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The state is read, and nothing that would have macOS ask somebody.
func TestHere_TheScriptAnswersWithTheState(t *testing.T) {
	t.Parallel()
	out, err := mac.Here()(t.Context(), "state")
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(out, &answer, jsonopt.Read); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !slices.Contains([]string{"not_asked", "refused", "write_only", "full"}, answer.State) {
		t.Errorf("the state is %q", answer.State)
	}
}
