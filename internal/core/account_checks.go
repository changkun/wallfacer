// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"sync"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

// AccountAccess is what a test of an account holds for: what the settings have to get in with,
// and how often somebody has signed in here.
type AccountAccess struct {
	token, key, address string
	signIns             int
}

// AccessTo returns what the agents of an account get in with under some settings.
func (a *App) AccessTo(id account.ID, settings envconfig.Config) AccountAccess {
	program, _ := harness.SignsIn(id)
	access := AccountAccess{signIns: a.signIns.Completed(program)}
	switch id {
	case account.Claude:
		access.token, access.key, access.address = settings.OAuthToken, settings.APIKey, settings.BaseURL
	case account.OpenAI:
		access.key, access.address = settings.OpenAIAPIKey, settings.OpenAIBaseURL
	case account.Grok:
		access.key = settings.XAIAPIKey
	case account.Latere:
		access.key, access.address = settings.LatereAPIKey, settings.LatereBaseURL
	}
	return access
}

// KeepCheck remembers a test, unless it was one of something that is not saved.
func (a *App) KeepCheck(id account.ID, tested AccountAccess, result AccountTestResult) {
	saved, err := envconfig.Parse(a.envFile)
	if err == nil && a.AccessTo(id, saved) == tested {
		a.checks.keep(id, tested, result)
	}
}

// accountChecks has the last test of each account until the server ends.
type accountChecks struct {
	mu   sync.Mutex
	last map[account.ID]accountCheck
}

type accountCheck struct {
	of     AccountAccess
	result AccountTestResult
}

func (c *accountChecks) keep(a account.ID, of AccountAccess, result AccountTestResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[account.ID]accountCheck{}
	}
	c.last[a] = accountCheck{of, result}
}

// find returns the last test of an account, or nil when it was for another access than the one
// of now.
func (c *accountChecks) find(a account.ID, now AccountAccess) *AccountTestResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.last[a]; ok && last.of == now {
		return &last.result
	}
	return nil
}
