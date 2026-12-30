// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"context"
	"os"
	"time"

	"latere.ai/x/topos/session"
	"latere.ai/x/topos/session/dir"
)

// kept is how long a conversation stays in which nothing is said. An agent that comes back
// later begins a new one and is told everything again.
const kept = 30 * 24 * time.Hour

// tidy removes the conversations that are too old. One that cannot be removed now is there
// the next time.
func tidy(ctx context.Context, store *dir.Store, folder string, now time.Time) {
	for cursor := ""; ; {
		all, next, err := store.List(ctx, session.ListOptions{Limit: 200, Cursor: cursor})
		if err != nil {
			return
		}
		for _, s := range all {
			// The store refuses it for one in which an agent works.
			if now.Sub(s.UpdatedAt) > kept && store.Delete(ctx, s.ID) == nil {
				_ = os.RemoveAll(spillOf(folder, s.ID))
			}
		}
		if cursor = next; next == "" {
			return
		}
	}
}
