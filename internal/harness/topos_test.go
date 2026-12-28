// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"errors"
	"testing"
)

// TestToposInUse verifies All() and the InProcess predicate surface Topos so
// callers can route it through the in-process seam.
func TestToposInUse(t *testing.T) {
	found := false
	for _, id := range All() {
		if id == Topos {
			found = true
		}
	}
	if !found {
		t.Error("All() does not include Topos")
	}
	if !InProcess(Topos) {
		t.Error("InProcess(Topos) = false, want true")
	}
	if InProcess(Claude) {
		t.Error("InProcess(Claude) = true, want false")
	}
}

// TestToposLaunchIsInProcess verifies that its Launch refuses with ErrInProcess so
// an accidental subprocess-path dispatch fails loudly rather than launching a
// bogus process.
func TestToposLaunchIsInProcess(t *testing.T) {
	h, _ := Lookup(Topos)
	if command, err := h.Launch(Request{Prompt: "hi"}); !errors.Is(err, ErrInProcess) || command.Args != nil {
		t.Errorf("Launch = %+v, %v, want ErrInProcess", command, err)
	}
}
