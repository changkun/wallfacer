// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
)

// A RuleHolder is who keeps people from doing what a rule is against.
//
//ts:export RuleHolder
type RuleHolder string

// Who sees to it that a rule is kept.
const (
	HeldHere    RuleHolder = "wallfacer" // only Wallfacer, and nobody who works around it
	HeldPerhaps RuleHolder = "unknown"   // the host does not say whether it does
	HeldByHost  RuleHolder = "host"      // the host of the repository as well
)

// RuleHolders returns the rules that the host of a repository can hold, and whether it does.
func (b *Board) RuleHolders(ctx context.Context, folder string) map[rules.Rule]RuleHolder {
	can := hostRules(b.rules.Of(folder))
	if len(can) == 0 {
		return nil
	}
	holds, err := b.hostHolds(ctx, folder)
	if err != nil {
		logger.Core.InfoContext(ctx, "what the host of a repository holds is not known", "folder", folder, "error", err)
	}
	in := map[rules.Rule]RuleHolder{}
	for rule, of := range can {
		switch does := of(holds); {
		case err != nil || does == nil:
			in[rule] = HeldPerhaps
		case *does:
			in[rule] = HeldByHost
		default:
			in[rule] = HeldHere
		}
	}
	return in
}

// hostRules returns which of the rules a host can hold, and what it says of each.
func hostRules(r rules.Rules) map[rules.Rule]func(github.Holds) *bool {
	can := map[rules.Rule]func(github.Holds) *bool{}
	switch r.Land {
	case rules.ByPull:
		can[rules.RuleLand] = func(h github.Holds) *bool { return &h.Pull }
	case rules.ByMerger:
		can[rules.RuleLand] = func(h github.Holds) *bool { return &h.Merger }
	}
	if r.Review == rules.ByPerson {
		can[rules.RuleReview] = func(h github.Holds) *bool { return &h.Approved }
	}
	if r.OwnersRelease {
		can[rules.RuleRelease] = func(h github.Holds) *bool { return h.Tag }
	}
	return can
}

var errNoHost = errors.New("the repository is on no host that can be asked")

// hostHolds asks the host of a repository what it keeps people from doing.
func (b *Board) hostHolds(ctx context.Context, folder string) (github.Holds, error) {
	remote := b.RemoteOf(folder)
	if remote == nil {
		return github.Holds{}, errNoHost
	}
	return b.github.Holds(ctx, remote.Repo, b.place.Repository(folder).Main(ctx), cmp.Or(b.newestRelease(ctx, folder), "v1.0.0"))
}

// newestRelease returns the newest version tag of a repository, or "" before the first.
func (b *Board) newestRelease(ctx context.Context, folder string) string {
	at, err := shipping.Newest(ctx, b.place, folder)
	if err != nil {
		return ""
	}
	history, err := release.Read(ctx, b.place, folder, at, 1)
	if err != nil || len(history.Releases) == 0 {
		return ""
	}
	return history.Releases[0].Tag
}
