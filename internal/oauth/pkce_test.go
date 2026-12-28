// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oauth

import (
	"encoding/hex"
	"errors"
	"testing"
)

func TestGenerateCodeVerifier(t *testing.T) {
	v, err := GenerateCodeVerifier()
	if err != nil {
		t.Fatalf("GenerateCodeVerifier: %v", err)
	}
	if len(v) != 43 {
		t.Errorf("verifier length = %d; want 43", len(v))
	}

	// Two calls must produce different values.
	v2, err := GenerateCodeVerifier()
	if err != nil {
		t.Fatalf("GenerateCodeVerifier (2nd): %v", err)
	}
	if v == v2 {
		t.Error("two calls returned the same verifier")
	}
}

func TestS256Challenge(t *testing.T) {
	// Known test vector: RFC 7636 Appendix B.
	// verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	// expected challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	want := "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	got := S256Challenge(verifier)
	if got != want {
		t.Errorf("S256Challenge(%q) = %q; want %q", verifier, got, want)
	}
}

func TestGenerateState(t *testing.T) {
	s, err := GenerateState()
	if err != nil {
		t.Fatalf("GenerateState: %v", err)
	}
	if len(s) != 32 {
		t.Errorf("state length = %d; want 32", len(s))
	}

	// Must be valid hex.
	if _, err := hex.DecodeString(s); err != nil {
		t.Errorf("state is not valid hex: %v", err)
	}

	// Two calls must produce different values.
	s2, err := GenerateState()
	if err != nil {
		t.Fatalf("GenerateState (2nd): %v", err)
	}
	if s == s2 {
		t.Error("two calls returned the same state")
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) {
	return 0, errors.New("rand failure")
}
