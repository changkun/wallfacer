// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package latere_test

import (
	"testing"

	"latere.ai/x/pkg/authkit/oidc"
)

// TestNew_EmptyConfigReturnsNil confirms the graceful-degrade contract we
// depend on: oidc.New with an empty oidc.Config must return nil, so callers can
// distinguish "no sign-in is configured" from "valid client" with a
// simple nil check at every request boundary.
func TestNew_EmptyConfigReturnsNil(t *testing.T) {
	if c := oidc.New(oidc.Config{}); c != nil {
		t.Fatalf("oidc.New(empty oidc.Config) = %v, want nil", c)
	}
}
