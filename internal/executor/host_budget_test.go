// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"testing"
)

// TestAcquireSlot_Unlimited proves MaxAgents=0 imposes no ceiling.
func TestAcquireSlot_Unlimited(t *testing.T) {
	b := NewHostBackend(HostBackendConfig{MaxAgents: 0})
	for i := range 8 {
		if _, err := b.acquireSlot(context.Background()); err != nil {
			t.Fatalf("unlimited budget blocked at %d: %v", i, err)
		}
	}
}
