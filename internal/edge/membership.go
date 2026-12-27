// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/rules"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// membership is what this computer has of the server that it has joined.
type membership struct {
	server *joinedServer
	rules  *rules.Book
}

func openMembership(configDir, envFile string) membership {
	m := membership{server: &joinedServer{kept: joining.In(envFile)}}
	var err error
	m.rules, err = rules.Open(configDir, func() string {
		joined, _ := m.server.membership()
		return joined.ID
	})
	if err != nil {
		logger.Main.Warn("what this computer has kept of its organization is lost until the server says it again", "error", err)
	}
	return m
}

// askRulesEvery is how often the server is asked without a reason: a notice gets lost with
// its connection, and nobody gives one of what the person spends on their other computers.
const askRulesEvery = 10 * time.Minute

// ruleKeeper keeps the rules of the organization as the server has them. While its person
// has switched the server off, nothing is asked, and the rules that are here go on to hold.
type ruleKeeper struct {
	gate    *coordinationGate
	book    *rules.Book
	version string // of Wallfacer
	changed func(context.Context)
}

// follow returns what asks for the rules until its context ends: when the bell rings, and
// from time to time. A new month is a change too, because nothing is spent in it yet.
func (k *ruleKeeper) follow(ruled <-chan struct{}) func(context.Context) {
	return func(ctx context.Context) {
		tick := time.NewTicker(askRulesEvery)
		defer tick.Stop()
		month := rules.Month(time.Now())
		for {
			select {
			case <-ctx.Done():
				return
			case <-ruled:
			case <-tick.C:
			}
			had := k.book.Given().Number
			changed, err := k.ask(ctx)
			if err != nil {
				logger.Main.InfoContext(ctx, "the rules of the organization may not be up to date", "error", err)
			}
			if now := rules.Month(time.Now()); changed || now != month {
				month = now
				k.changed(ctx)
			}
			if k.book.Given().Number == had {
				continue
			}
			if _, err := k.ask(ctx); err != nil { // which tells the server that they are here
				logger.Main.InfoContext(ctx, "the server does not know yet that its rules are here", "error", err)
			}
		}
	}
}

func (k *ruleKeeper) ask(ctx context.Context) (changed bool, err error) {
	m, joined := k.gate.Joined()
	if !joined {
		return k.book.Leave()
	}
	if !k.gate.OptedIn() {
		return false, nil
	}
	given, ok, err := m.Server.Rules(ctx, k.gate.servers.joined.tokenOf(m), k.book.Report(k.version))
	if !ok || err != nil {
		return false, err
	}
	return k.book.Take(m.ID, given)
}
