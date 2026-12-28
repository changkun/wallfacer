// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package prompts

import (
	"regexp"
	"testing"
)

// ---------------------------------------------------------------------------
// NewDataKey
// ---------------------------------------------------------------------------

var hex16 = regexp.MustCompile(`^[0-9a-f]{16}$`)

// TestNewDataKeyShape verifies a fresh key is 16 lowercase hex chars, like
// the name of every folder in data/.
func TestNewDataKeyShape(t *testing.T) {
	k := NewDataKey()
	if !hex16.MatchString(k) {
		t.Fatalf("expected 16-char hex key, got %q", k)
	}
}

// TestNewDataKeyUnique verifies successive calls return distinct keys: identity
// is independent of the folder set, so two workspaces never collide by storage.
func TestNewDataKeyUnique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := range 1000 {
		k := NewDataKey()
		if seen[k] {
			t.Fatalf("NewDataKey returned a duplicate key %q after %d draws", k, i)
		}
		seen[k] = true
	}
}
