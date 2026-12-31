// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"slices"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

// FailPullGone is a pull request that is not open, or no longer.
var FailPullGone = failure.New(failure.NotFound, "pull_request_not_open",
	"This pull request is not open any more.")

// FindPull returns an open pull request, with its reviews when its ID is in asked.
func (b *Board) FindPull(ctx context.Context, place shipping.Place, number int, asked []string) (github.Pull, *Refusal) {
	known := b.shipped.Get(ctx, place, "", asked, shippingAge)
	pulls := known.State.Pulls
	i := slices.IndexFunc(pulls, func(p github.Pull) bool { return p.Number == number && p.State == github.PullOpen })
	switch {
	case i >= 0:
		return pulls[i], nil
	case known.Err != nil:
		return github.Pull{}, &Refusal{Failure: GitHubFailure(known.Err), Cause: known.Err}
	}
	return github.Pull{}, &Refusal{Failure: FailPullGone}
}

// HostChanged has the host asked again about a branch, because something was done there.
func (a *App) HostChanged(place shipping.Place) { a.shipped.Forget(place) }
