// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

// accountAccess is what a test of an account holds for: what the settings have to get in with,
// and how often somebody has signed in here.
type accountAccess struct {
	token, key, address string
	signIns             int
}

// accessTo returns what the agents of an account get in with under some settings.
func (h *Handler) accessTo(a account.ID, settings envconfig.Config) accountAccess {
	program, _ := harness.SignsIn(a)
	access := accountAccess{signIns: h.signIns.Completed(program)}
	switch a {
	case account.Claude:
		access.token, access.key, access.address = settings.OAuthToken, settings.APIKey, settings.BaseURL
	case account.OpenAI:
		access.key, access.address = settings.OpenAIAPIKey, settings.OpenAIBaseURL
	case account.Cursor:
		access.key = settings.CursorAPIKey
	case account.Latere:
		access.key, access.address = settings.LatereAPIKey, settings.LatereBaseURL
	}
	return access
}

// keepCheck remembers a test, unless it was one of something that is not saved.
func (h *Handler) keepCheck(a account.ID, tested accountAccess, result accountTestResponse) {
	saved, err := envconfig.Parse(h.envFile)
	if err == nil && h.accessTo(a, saved) == tested {
		h.checks.keep(a, tested, result)
	}
}

// accountChecks has the last test of each account until the server ends.
type accountChecks struct {
	mu   sync.Mutex
	last map[account.ID]accountCheck
}

type accountCheck struct {
	of     accountAccess
	result accountTestResponse
}

func (c *accountChecks) keep(a account.ID, of accountAccess, result accountTestResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[account.ID]accountCheck{}
	}
	c.last[a] = accountCheck{of, result}
}

// find returns the last test of an account, or nil when it was for another access than the one
// of now.
func (c *accountChecks) find(a account.ID, now accountAccess) *accountTestResponse {
	c.mu.Lock()
	defer c.mu.Unlock()
	if last, ok := c.last[a]; ok && last.of == now {
		return &last.result
	}
	return nil
}
