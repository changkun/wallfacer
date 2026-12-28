// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"time"

	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/rules"
)

// askRulesEvery is how often the server is asked without a reason: a notice gets lost with
// its connection, and with the question the server gets what was spent here.
const askRulesEvery = 10 * time.Minute

// ruleKeeper keeps the rules of an organization as its server has them. While the person has
// switched the servers off, nothing is asked, and the rules that are here go on to hold.
type ruleKeeper struct {
	at       func() (server joining.Server, token string, on bool)
	computer string // the ID of this one at the server
	book     *rules.Book
	version  string // of Wallfacer
	changed  func()
}

// follow asks for the rules until ctx ends: when the bell rings, and from time to time.
func (k *ruleKeeper) follow(ctx context.Context, ruled <-chan struct{}) {
	tick := time.NewTicker(askRulesEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ruled:
		case <-tick.C:
		}
		had := k.book.Given(k.computer).Number
		changed, err := k.ask(ctx)
		if err != nil {
			logger.Main.InfoContext(ctx, "the rules of the organization may not be up to date", "error", err)
		}
		if changed {
			k.changed()
		}
		if k.book.Given(k.computer).Number == had {
			continue
		}
		if _, err := k.ask(ctx); err != nil { // which tells the server that they are here
			logger.Main.InfoContext(ctx, "the server does not know yet that its rules are here", "error", err)
		}
	}
}

func (k *ruleKeeper) ask(ctx context.Context) (changed bool, err error) {
	server, token, on := k.at()
	if !on {
		return false, nil
	}
	given, ok, err := server.Rules(ctx, token, k.book.Report(k.computer, k.version))
	if !ok || err != nil || ctx.Err() != nil {
		return false, err
	}
	return k.book.Take(k.computer, given)
}
