// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// --- SpecCompletionHook tests ---

// A finished task that goes on lands again. Its spec was completed by the first time
// and may have been changed since.
func TestCompletionHook_OnlyTheFirstLanding(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	spectest.Write(t, ws, "specs/local/hooktest.md", spectest.Validated)
	SpecCompletionHook(func() []spec.Place { return spectest.In(ws) }, nil)(store.Task{
		SpecSourcePath: "specs/local/hooktest.md", Merges: make([]store.Merge, 2),
	})
	s, err := spec.ParseFile(filepath.Join(ws, "specs/local/hooktest.md"))
	if err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	if s.Status != spec.StatusValidated {
		t.Errorf("status = %q, want it as it was", s.Status)
	}
}
