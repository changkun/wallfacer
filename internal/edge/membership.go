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
	m.rules, err = rules.Open(configDir, func() []string {
		if joined, ok := m.server.membership(); ok {
			return []string{joined.ID}
		}
		return nil
	})
	if err != nil {
		logger.Main.Warn("what this computer has kept of its organization is lost until the server says it again", "error", err)
	}
	return m
}

// askRulesEvery is how often the server is asked without a reason: a notice gets lost with
// its connection, and with the question the server gets what was spent here.
const askRulesEvery = 10 * time.Minute

// ruleKeeper keeps the rules of the organization as the server has them. While its person
// has switched the server off, nothing is asked, and the rules that are here go on to hold.
type ruleKeeper struct {
	gate    *coordinationGate
	book    *rules.Book
	version string // of Wallfacer
	changed func()
}

// follow returns what asks for the rules until its context ends: when the bell rings, and
// from time to time.
func (k *ruleKeeper) follow(ruled <-chan struct{}) func(context.Context) {
	return func(ctx context.Context) {
		tick := time.NewTicker(askRulesEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ruled:
			case <-tick.C:
			}
			m, _ := k.gate.Joined()
			had := k.book.Given(m.ID).Number
			changed, err := k.ask(ctx)
			if err != nil {
				logger.Main.InfoContext(ctx, "the rules of the organization may not be up to date", "error", err)
			}
			if changed {
				k.changed()
			}
			if k.book.Given(m.ID).Number == had {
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
	given, ok, err := m.Server.Rules(ctx, k.gate.servers.joined.tokenOf(m), k.book.Report(m.ID, k.version))
	if !ok || err != nil {
		return false, err
	}
	return k.book.Take(m.ID, given)
}
