// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"errors"
	"strings"
	"testing"
)

// TestToposRegistered verifies the native harness is a registry citizen so the
// UI selector, default resolution, and per-task pinning treat it uniformly.
func TestToposRegistered(t *testing.T) {
	h, ok := Lookup(Topos)
	if !ok {
		t.Fatal("Topos harness not registered")
	}
	if h.ID() != Topos {
		t.Errorf("ID() = %q, want %q", h.ID(), Topos)
	}
	if !Topos.IsValid() {
		t.Error("Topos.IsValid() = false, want true (registration-based)")
	}
}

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

// TestToposParseEventUnknown verifies ParseEvent records rather than errors,
// matching the schema-drift contract the CLI harnesses follow.
func TestToposParseEventUnknown(t *testing.T) {
	h, _ := Lookup(Topos)
	ev, err := h.ParseEvent([]byte(`{"x":1}`))
	if err != nil {
		t.Fatalf("ParseEvent err = %v, want nil", err)
	}
	if ev.Kind != KindUnknown {
		t.Errorf("ParseEvent kind = %v, want KindUnknown", ev.Kind)
	}
}

// TestToposCredentialRequiredIsOneSentence holds the user-facing refusal to
// a single sentence that names the credential and where to set it.
func TestToposCredentialRequiredIsOneSentence(t *testing.T) {
	msg := ToposCredentialRequired
	if !strings.HasSuffix(msg, ".") || strings.Contains(msg, ". ") {
		t.Errorf("%q is not a single sentence", msg)
	}
	for _, want := range []string{"API key for Claude", "Settings > Models"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%q does not mention %q", msg, want)
		}
	}
}
