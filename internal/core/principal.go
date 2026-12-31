// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"latere.ai/x/wallfacer/internal/auth"
)

// PersonIn returns the ID of the person whom ctx names, or "" when nobody is signed in. It is
// written down with what they make, and decides nothing.
func PersonIn(ctx context.Context) string {
	if who, ok := auth.PrincipalFromContext(ctx); ok {
		return who.Sub
	}
	return ""
}
