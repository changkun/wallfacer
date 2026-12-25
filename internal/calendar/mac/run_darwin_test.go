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

// Of an event that is not there nothing can be changed, also on a Mac that allows it.
func TestHere_TheScriptKnowsTheCommandsForAnEvent(t *testing.T) {
	t.Parallel()
	const nowhere, nothing = "no-such-calendar", `{"uid":"no-such-event","occurrence":{"day":"2026-12-25"},"start":{"day":"2026-12-25"}}`
	for _, command := range [][]string{{"load", nowhere, nothing}, {"change", nowhere, nothing, "1", "{}"}, {"remove", nowhere, nothing, "1"}} {
		out, err := mac.Here()(t.Context(), command[0], command[1:]...)
		if err != nil {
			t.Fatal(err)
		}
		var answer struct {
			State string `json:"state"`
		}
		if err := json.Unmarshal(out, &answer, jsonopt.Read); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if !slices.Contains([]string{"not_asked", "refused", "write_only", "gone"}, answer.State) {
			t.Errorf("%s: the state is %q", command[0], answer.State)
		}
	}
}
