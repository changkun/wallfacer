// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import "testing"

// TestResumes checks which harnesses continue a session. The runner starts the
// others with the whole task again.
func TestResumes(t *testing.T) {
	for id, want := range map[ID]bool{Claude: true, Codex: false, Cursor: true, OpenCode: true, Pi: true, Topos: false} {
		h, ok := Lookup(id)
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		if got := h.Resumes(); got != want {
			t.Errorf("%s resumes = %v, want %v", id, got, want)
		}
	}
}
