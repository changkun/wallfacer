// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/v2"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// A Budget is what a task may take, as its person thinks. Nothing is stopped by it. A part
// that is 0 has no bound.
//
//ts:export
type Budget struct {
	Minutes int     `json:"minutes,omitzero"` // in which agents work, all turns together
	CostUSD float64 `json:"cost_usd,omitzero"`
	Tokens  int     `json:"tokens,omitzero"` // all input tokens
}

// hourOfEveryTask is the time in minutes that every task had before schema version 6 when
// nobody had chosen another one.
const hourOfEveryTask = 60

// budgetOfLimits returns the budget of a task that was stored with limits, before schema
// version 6.
func budgetOfLimits(raw []byte) (Budget, error) {
	var limits struct {
		Timeout        int     `json:"timeout"`
		MaxCostUSD     float64 `json:"max_cost_usd"`
		MaxInputTokens int     `json:"max_input_tokens"`
	}
	if err := json.Unmarshal(raw, &limits, jsonopt.Read); err != nil {
		return Budget{}, err
	}
	if limits.Timeout == hourOfEveryTask {
		limits.Timeout = 0
	}
	return Budget{Minutes: limits.Timeout, CostUSD: limits.MaxCostUSD, Tokens: limits.MaxInputTokens}, nil
}
