// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"log/slog"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
)

// sharesSpecs returns a function that pushes what was committed in the places since the call,
// where the work of the workspace is pushed. So a spec that a button changes gets to others like
// one that a chat writes. Nobody waits for the push. When nothing was committed there is none:
// it would take along what the person has committed and not pushed. Specs in the app go nowhere.
func (b *Board) sharesSpecs(ctx context.Context, places []spec.Place) (share func()) {
	before := map[string]string{}
	for _, place := range places {
		if place.Outside() {
			continue
		}
		folder := place.Folder
		if at, err := gitref.Tip(ctx, folder, "HEAD"); err == nil {
			before[folder] = at
		}
	}
	ctx = context.WithoutCancel(ctx)
	return func() {
		for folder, was := range before {
			if at, err := gitref.Tip(ctx, folder, "HEAD"); err != nil || at == was {
				continue
			}
			if b.landsFromHere(ctx, folder, b.record().ShippingFor(folder).Land) == shipchoice.LandPush {
				b.goBackground("push-specs", func() { pushBranch(ctx, folder) })
			}
		}
	}
}

// pushBranch pushes the branch that a folder has checked out, once: what others do
// not get now goes along with the next work that lands. Where work goes through
// pull requests nothing is pushed past them.
func pushBranch(ctx context.Context, folder string) {
	branch, err := cmdexec.Git(folder, "branch", "--show-current").WithContext(ctx).Output()
	if err != nil || branch == "" || !gitorigin.IsSet(ctx, folder) {
		return
	}
	if err := gitremote.Push(ctx, folder, "HEAD:refs/heads/"+gitbranch.Upstream(ctx, folder, branch)); err != nil {
		slog.Warn("the specs of a chat are not pushed", "folder", folder, "err", err)
	}
}
