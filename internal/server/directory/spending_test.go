// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/server/directory"
)

// monthsAgo returns a month before this one.
func monthsAgo(n int) string {
	now := time.Now().UTC()
	return rules.Month(time.Date(now.Year(), now.Month()-time.Month(n), 1, 0, 0, 0, 0, time.UTC))
}

// spends has a computer say what a ledger has, and returns what it is told of the others.
func spends(t *testing.T, d *directory.Directory, computer directory.Edge, ledger string, months ...rules.Spending) float64 {
	t.Helper()
	elsewhere := must[rules.Spending](t)(d.Spend(t.Context(), computer, rules.Report{Ledger: ledger, Spent: months}))
	if elsewhere.Month != monthsAgo(0) {
		t.Errorf("the computer is told of %q", elsewhere.Month)
	}
	return elsewhere.USD
}

// spenders writes down what somebody sees: each member with the amount, the tokens and those
// without a cost of each month.
func spenders(t *testing.T, d *directory.Directory, who directory.Person, slug string) string {
	t.Helper()
	var all []string
	for _, s := range must[[]directory.Spender](t)(d.Spenders(t.Context(), who.ID, slug)) {
		line := s.Person.Name
		for _, m := range s.Months {
			line += fmt.Sprintf(" %s $%v %d/%d", m.Month, m.USD, m.Tokens, m.Unpriced)
		}
		all = append(all, line)
	}
	return strings.Join(all, "; ")
}

// TestSpending_OfAMember is the sum of their computers, for an owner and for themselves.
func TestSpending_OfAMember(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		joins := func(who directory.Person, slug string) directory.Edge {
			t.Helper()
			return must[directory.Edge](t)(d.Edge(t.Context(), join(t, d, who.ID, slug)))
		}
		laptop, studio, hers := joins(bob, slug), joins(bob, slug), joins(ada, slug)
		sees := func(who directory.Person, want string) {
			t.Helper()
			if got := spenders(t, d, who, slug); got != want {
				t.Errorf("%s sees %q, want %q", who.Name, got, want)
			}
		}
		now, before := monthsAgo(0), monthsAgo(1)
		sees(ada, "")
		if got := spends(t, d, laptop, "l1", rules.Spending{Month: now, USD: 2, Tokens: 10}, rules.Spending{Month: before, USD: 1, Tokens: 5}); got != 0 {
			t.Errorf("elsewhere %v is spent", got)
		}
		if got := spends(t, d, studio, "l2", rules.Spending{Month: now, USD: 0.5, Tokens: 7, Unpriced: 3}); got != 2 {
			t.Errorf("elsewhere %v is spent", got)
		}
		if got := spends(t, d, laptop, "l1", rules.Spending{Month: now, USD: 3, Tokens: 12}); got != 0.5 {
			t.Errorf("elsewhere %v is spent", got)
		}
		if got := spends(t, d, hers, "l3", rules.Spending{Month: now, USD: 9, Tokens: 1}); got != 0 {
			t.Errorf("the owner has spent %v elsewhere", got)
		}
		bobs := fmt.Sprintf("bob %s $3.5 19/3 %s $1 5/0", now, before)
		sees(ada, fmt.Sprintf("ada %s $9 1/0; %s", now, bobs))
		sees(bob, bobs)
		if _, err := d.Spenders(t.Context(), "a stranger", slug); err == nil {
			t.Error("a stranger sees what the members spend")
		}

		// A computer that joins anew has the same ledger. Another member cannot take its place.
		ok(t, d.RemoveEdge(t.Context(), bob.ID, laptop.ID))
		sees(bob, bobs)
		spends(t, d, joins(bob, slug), "l1", rules.Spending{Month: now, USD: 3, Tokens: 12})
		spends(t, d, hers, "l1", rules.Spending{Month: now, USD: 1, Tokens: 1})
		sees(ada, fmt.Sprintf("ada %s $10 2/0; %s", now, bobs))

		// What cannot be true, or is too old, is not kept.
		for _, wrong := range []rules.Report{
			{Ledger: "l3", Spent: []rules.Spending{{Month: monthsAgo(13), USD: 1}, {Month: "never", USD: 1}, {Month: now, USD: -5}}},
			{Spent: []rules.Spending{{Month: now, USD: 100}}},
			{Ledger: strings.Repeat("l", 37), Spent: []rules.Spending{{Month: now, USD: 100}}},
			{Ledger: "a\x00b", Spent: []rules.Spending{{Month: now, USD: 100}}},
			{Ledger: "\xff", Spent: []rules.Spending{{Month: now, USD: 100}}},
		} {
			must[rules.Spending](t)(d.Spend(t.Context(), hers, wrong))
		}
		sees(ada, fmt.Sprintf("ada %s $10 2/0; %s", now, bobs))

		ok(t, d.RemoveMember(t.Context(), ada.ID, slug, bob.ID))
		sees(ada, fmt.Sprintf("ada %s $10 2/0", now))
		if _, err := d.Spend(t.Context(), studio, rules.Report{Ledger: "l2", Spent: []rules.Spending{{Month: now, USD: 8, Tokens: 1}}}); err == nil {
			t.Error("a computer of somebody who has left says what they have spent")
		}
		sees(ada, fmt.Sprintf("ada %s $10 2/0", now))
	})
}

// TestSpending_IsNotTold once an owner has said so, and what was told before is gone.
func TestSpending_IsNotTold(t *testing.T) {
	each(t, func(t *testing.T, d *directory.Directory) {
		ada, bob, slug := team(t, d)
		his := must[directory.Edge](t)(d.Edge(t.Context(), join(t, d, bob.ID, slug)))
		month := rules.Spending{Month: monthsAgo(0), USD: 2, Tokens: 10}
		spends(t, d, his, "l1", month)
		about := rules.Rules{Repositories: []string{"github.com/acme/*"}, SpendingHidden: true}
		ok(t, d.SetRules(t.Context(), ada.ID, slug, 0, about))
		if got := spenders(t, d, ada, slug); got != "" {
			t.Errorf("there is still %q", got)
		}
		spends(t, d, his, "l1", month) // from a computer that does not know it yet
		if got := spends(t, d, his, "l2"); got != 0 || spenders(t, d, ada, slug) != "" {
			t.Errorf("%v is kept", got)
		}
		about.SpendingHidden = false
		ok(t, d.SetRules(t.Context(), ada.ID, slug, 1, about))
		spends(t, d, his, "l1", month)
		if spenders(t, d, ada, slug) == "" {
			t.Error("nothing is told again")
		}
	})
}
