// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping"
)

// A ruleHolder is who keeps people from doing what a rule is against.
//
//ts:export RuleHolder
type ruleHolder string

// Who sees to it that a rule is kept.
const (
	heldHere    ruleHolder = "wallfacer" // only Wallfacer, and nobody who works around it
	heldPerhaps ruleHolder = "unknown"   // the host does not say whether it does
	heldByHost  ruleHolder = "host"      // the host of the repository as well
)

// ruleHolders are the rules that a host can hold, and whether it does.
//
//ts:export RuleHolders
type ruleHolders struct {
	Holders map[rules.Rule]ruleHolder `json:"holders"`
}

// hostSays is how long a person waits for a host that does not answer.
const hostSays = 10 * time.Second

// GetRuleHolders answers for each rule of the workspace that a host can hold whether it
// does. One that a host does not hold for all of the repositories is held here.
func (b *Board) GetRuleHolders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hostSays)
	defer cancel()
	folders := b.Folders()
	said := make([]map[rules.Rule]ruleHolder, len(folders))
	var asked errgroup.Group
	asked.SetLimit(readAtOnce)
	for i, folder := range folders {
		asked.Go(func() error {
			said[i] = b.holdersIn(ctx, folder)
			return nil
		})
	}
	_ = asked.Wait() // what a host does not say is among the answers
	answer := ruleHolders{Holders: map[rules.Rule]ruleHolder{}}
	least := map[ruleHolder]int{heldHere: 1, heldPerhaps: 2, heldByHost: 3}
	for _, in := range said {
		for rule, holder := range in {
			if at := answer.Holders[rule]; at == "" || least[holder] < least[at] {
				answer.Holders[rule] = holder
			}
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// holdersIn returns the rules that the host of a repository can hold, and whether it does.
func (b *Board) holdersIn(ctx context.Context, folder string) map[rules.Rule]ruleHolder {
	can := hostRules(b.rules.Of(folder))
	if len(can) == 0 {
		return nil
	}
	holds, err := b.hostHolds(ctx, folder)
	if err != nil {
		logger.Handler.InfoContext(ctx, "what the host of a repository holds is not known", "folder", folder, "error", err)
	}
	in := map[rules.Rule]ruleHolder{}
	for rule, of := range can {
		switch does := of(holds); {
		case err != nil || does == nil:
			in[rule] = heldPerhaps
		case *does:
			in[rule] = heldByHost
		default:
			in[rule] = heldHere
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
	remote := b.remoteOf(folder)
	if remote == nil {
		return github.Holds{}, errNoHost
	}
	return b.github.Holds(ctx, remote.Repo, shipping.BranchOf(ctx, folder), cmp.Or(newestRelease(ctx, folder), "v1.0.0"))
}

// newestRelease returns the newest version tag of a repository, or "" before the first.
func newestRelease(ctx context.Context, folder string) string {
	at, err := shipping.Newest(ctx, folder)
	if err != nil {
		return ""
	}
	history, err := release.Read(ctx, folder, at, 1)
	if err != nil || len(history.Releases) == 0 {
		return ""
	}
	return history.Releases[0].Tag
}
