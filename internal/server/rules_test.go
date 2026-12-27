// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// TestRules_ReachEachComputer has an owner say something, a computer that is connected hear
// of it and ask, and the page say which computers have it.
func TestRules_ReachEachComputer(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	carol := w.arrive(t, "carol")
	hers, his, stranger := w.join(t, ada, org), w.join(t, bob, org), w.join(t, carol, carol.me().Open)
	his.ask("PUT", "/api/edge/rules", rules.Report{Version: "v0.9.0"}).ok()
	bobs, carols := his.connect(), stranger.connect()
	hears := func() {
		t.Helper()
		if got, err := readFrom[teamboard.Notice](bobs); err != nil || got.Type != rules.FrameRules {
			t.Fatalf("the computer hears %+v, %v", got, err)
		}
	}
	at := "/api/o/" + org + "/rules"
	page := func(b *browser) OrganizationRules { return read[OrganizationRules](b.ask("GET", at, nil)) }
	if got := page(ada); got.Number != 0 || len(got.Computers) != 2 || got.Computers[0].Current || !got.Computers[1].Current {
		t.Errorf("before a rule the page has %+v", got)
	}

	says := RulesChange{Rules: rules.Rules{Repositories: []string{"github.com/acme/tally"}, Land: rules.ByPull}}
	bob.ask("PUT", at, says).refused(http.StatusForbidden, "owner_required")
	ada.ask("PUT", at, says).ok()
	hears()
	if got := page(ada).Computers; got[1].Person != "bob" || got[1].Version != "v0.9.0" || got[1].Current {
		t.Errorf("before it has asked, the computer is %+v", got[1])
	}
	given := read[rules.Given](his.ask("PUT", "/api/edge/rules", rules.Report{Version: "v0.9.0"}))
	if given.Number != 1 || given.Owner || given.Rules.Land != rules.ByPull || given.Organization == "" {
		t.Errorf("the computer is given %+v", given)
	}
	his.ask("PUT", "/api/edge/rules", rules.Report{Number: given.Number, Version: "v0.9.0"}).ok()
	if got := page(bob); got.Rules.Land != rules.ByPull || len(got.Computers) != 1 || !got.Computers[0].Current {
		t.Errorf("a member reads %+v", got)
	}

	ada.ask("PATCH", "/api/o/"+org+"/members/"+bob.me().ID, RolePatch{Role: directory.Owner}).ok()
	hears()
	if given := read[rules.Given](his.ask("PUT", "/api/edge/rules", rules.Report{Number: 1})); !given.Owner {
		t.Error("the computer does not learn that its person is an owner")
	}

	// Had Carol's computer heard of it, that would have come first.
	carols.comment("mine")
	carols.says(carol.me().ID, "mine")
	hers.ask("DELETE", "/api/edge", nil).ok()
	hers.ask("PUT", "/api/edge/rules", rules.Report{}).refused(http.StatusUnauthorized, "edge_token_invalid")
}

// TestSpending_IsToldToOwners and to the member that it is about, and each computer learns
// what was spent on the others.
func TestSpending_IsToldToOwners(t *testing.T) {
	w := newWorld(t)
	ada, bob, org := w.found(t)
	laptop, studio := w.join(t, bob, org), w.join(t, bob, org)
	says := func(c *edge, ledger string, usd float64) rules.Given {
		t.Helper()
		return read[rules.Given](c.ask("PUT", "/api/edge/rules", rules.Report{
			Version: "v0.9.0", Ledger: ledger, Spent: []rules.Spending{{Month: rules.Month(time.Now()), USD: usd, Tokens: 10}},
		}))
	}
	if given := says(laptop, "l1", 2.5); given.Elsewhere.USD != 0 || given.ID == "" {
		t.Errorf("the first computer is given %+v", given)
	}
	if given := says(studio, "l2", 1); given.Elsewhere.USD != 2.5 || given.Elsewhere.Month != rules.Month(time.Now()) {
		t.Errorf("the second computer is given %+v", given)
	}
	at := "/api/o/" + org
	page := func(b *browser) OrganizationSpending {
		return read[OrganizationSpending](b.ask("GET", at+"/spending", nil))
	}
	if got := page(ada); got.Month != rules.Month(time.Now()) || len(got.Members) != 1 || got.Members[0].Name != "bob" || got.Members[0].Months[0].USD != 3.5 {
		t.Errorf("an owner reads %+v", got)
	}
	bob.ask("PATCH", at+"/members/"+bob.me().ID, RolePatch{Role: directory.Owner}).refused(http.StatusForbidden, "owner_required")
	if got := page(bob); len(got.Members) != 1 || got.Members[0].ID != bob.me().ID {
		t.Errorf("the member reads %+v", got)
	}
	ada.ask("PUT", at+"/rules", RulesChange{Rules: rules.Rules{SpendingHidden: true}}).ok()
	if got := page(ada); len(got.Members) != 0 {
		t.Errorf("once nobody is to be told, an owner reads %+v", got)
	}
}

func TestRules_WhatIsRefused(t *testing.T) {
	w := newWorld(t)
	ada, _, org := w.found(t)
	at := "/api/o/" + org + "/rules"
	for code, wrong := range map[string]rules.Rules{
		"rule_repository_invalid":  {Repositories: []string{"github.com"}},
		"rule_invalid":             {Land: "ftp"},
		"rules_exclude_each_other": {Land: rules.ByPush, Review: rules.ByPerson},
		"rule_path_invalid":        {LookAt: []string{"../secrets"}},
	} {
		ada.ask("PUT", at, RulesChange{Rules: wrong}).refused(http.StatusUnprocessableEntity, code)
	}
	ada.ask("PUT", at, RulesChange{Rules: rules.Rules{Land: rules.ByPull}}).ok()
	ada.ask("PUT", at, RulesChange{}).refused(http.StatusConflict, "rules_changed")
	w.arrive(t, "mallory").ask("GET", at, nil).refused(http.StatusNotFound, "not_found")
}
