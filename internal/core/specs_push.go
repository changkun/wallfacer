// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"log/slog"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
)

// SharesSpecs returns a function that pushes what was committed in the places since the call,
// where the work of the workspace is pushed. So a spec that a button changes gets to others like
// one that a chat writes. Nobody waits for the push. When nothing was committed there is none:
// it would take along what the person has committed and not pushed. Specs in the app go nowhere.
func (b *Board) SharesSpecs(ctx context.Context, places []spec.Place) (share func()) {
	before := map[string]string{}
	for _, place := range places {
		if place.Outside() {
			continue
		}
		folder := place.Folder
		if at, err := b.place.Repository(folder).Commit(ctx, "HEAD"); err == nil {
			before[folder] = at
		}
	}
	ctx = context.WithoutCancel(ctx)
	return func() {
		for folder, was := range before {
			if at, err := b.place.Repository(folder).Commit(ctx, "HEAD"); err != nil || at == was {
				continue
			}
			if b.LandsFromHere(ctx, folder, b.Record().ShippingFor(folder).Land) == shipchoice.LandPush {
				b.GoBackground("push-specs", func() { b.pushBranch(ctx, folder) })
			}
		}
	}
}

// pushBranch pushes the branch that a folder has checked out, once: what others do
// not get now goes along with the next work that lands. Where work goes through
// pull requests nothing is pushed past them.
func (a *App) pushBranch(ctx context.Context, folder string) {
	if err := a.place.Repository(folder).Push(ctx); err != nil {
		slog.Warn("the specs of a chat are not pushed", "folder", folder, "err", err)
	}
}
