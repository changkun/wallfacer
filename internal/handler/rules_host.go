// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
)

// ruleHolders are the rules that a host can hold, and whether it does.
//
//ts:export RuleHolders
type ruleHolders struct {
	Holders map[rules.Rule]core.RuleHolder `json:"holders"`
}

// hostSays is how long a person waits for a host that does not answer.
const hostSays = 10 * time.Second

// GetRuleHolders answers for each rule of the workspace that a host can hold whether it
// does. One that a host does not hold for all of the repositories is held here.
func (b *Board) GetRuleHolders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), hostSays)
	defer cancel()
	folders := b.Folders()
	said := make([]map[rules.Rule]core.RuleHolder, len(folders))
	var asked errgroup.Group
	asked.SetLimit(core.ReadAtOnce)
	for i, folder := range folders {
		asked.Go(func() error {
			said[i] = b.RuleHolders(ctx, folder)
			return nil
		})
	}
	_ = asked.Wait() // what a host does not say is among the answers
	answer := ruleHolders{Holders: map[rules.Rule]core.RuleHolder{}}
	least := map[core.RuleHolder]int{core.HeldHere: 1, core.HeldPerhaps: 2, core.HeldByHost: 3}
	for _, in := range said {
		for rule, holder := range in {
			if at := answer.Holders[rule]; at == "" || least[holder] < least[at] {
				answer.Holders[rule] = holder
			}
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}
