// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules_test

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/rules"
)

// ofAcmeWith are rules of Acme that say more, as its server gives them to the computer c1.
func ofAcmeWith(change func(*rules.Given)) rules.Given {
	given := ofAcme
	given.ID = "acme"
	change(&given)
	return given
}

func take(t *testing.T, b *rules.Book, computer string, change func(*rules.Given)) {
	t.Helper()
	if _, err := b.Take(computer, ofAcmeWith(change)); err != nil {
		t.Fatal(err)
	}
}

func spend(t *testing.T, b *rules.Book, usd float64, tokens int64, folders ...string) {
	t.Helper()
	if err := b.Spend(usd, tokens, folders...); err != nil {
		t.Fatal(err)
	}
}

func says(t *testing.T, b *rules.Book, want ...rules.Spending) (ledger string) {
	t.Helper()
	got := b.Report("v1")
	if got.Version != "v1" || got.Number != b.Given().Number || (got.Ledger != "") != (len(want) > 0) || !reflect.DeepEqual(got.Spent, want) {
		t.Errorf("the computer says %+v, want %+v", got, want)
	}
	return got.Ledger
}

func plain(*rules.Given) {}

// TestLedger_CountsWorkUnderTheRules and no other, whichever agent did it.
func TestLedger_CountsWorkUnderTheRules(t *testing.T) {
	tally, notes := at(t, "git@github.com:acme/tally.git"), at(t, "git@github.com:acme/notes.git")
	synctest.Test(t, func(t *testing.T) { // whose clock stands at the first of January 2000
		b := open(t, t.TempDir(), func() string { return "c1" })
		spend(t, b, 1, 10, tally)
		take(t, b, "c1", plain)
		says(t, b)
		spend(t, b, 1, 10, notes)
		spend(t, b, 1, 10)
		spend(t, b, 0, 0, tally)
		says(t, b)
		spend(t, b, 1.5, 100, notes, tally)
		spend(t, b, 0, 40, tally) // by an agent that does not say what it costs
		spend(t, b, 0.25, 7, tally)
		says(t, b, rules.Spending{Month: "2000-01", USD: 1.75, Tokens: 147, Unpriced: 40})
		if got := b.Spent(); got != 1.75 {
			t.Errorf("this month %v is spent", got)
		}

		time.Sleep(31 * 24 * time.Hour)
		if got := b.Spent(); got != 0 {
			t.Errorf("in the next month %v is spent before anything has run", got)
		}
		spend(t, b, 3, 1, tally)
		says(t, b, rules.Spending{Month: "2000-01", USD: 1.75, Tokens: 147, Unpriced: 40}, rules.Spending{Month: "2000-02", USD: 3, Tokens: 1})
		time.Sleep(367 * 24 * time.Hour) // the second of February 2001
		spend(t, b, 4, 1, tally)
		says(t, b, rules.Spending{Month: "2000-02", USD: 3, Tokens: 1}, rules.Spending{Month: "2001-02", USD: 4, Tokens: 1})
	})
}

// TestLedger_IsOfOneOrganization and has the same name after a restart, and when the computer
// joins it again.
func TestLedger_IsOfOneOrganization(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	synctest.Test(t, func(t *testing.T) {
		dir, joined := t.TempDir(), "c1"
		b := open(t, dir, func() string { return joined })
		take(t, b, "c1", plain)
		spend(t, b, 2, 10, tally)
		month := rules.Spending{Month: "2000-01", USD: 2, Tokens: 10}
		name := says(t, b, month)

		b = open(t, dir, func() string { return joined })
		joined = "c2"
		if _, err := b.Leave(); err != nil {
			t.Fatal(err)
		}
		if says(t, b); b.Spent() != 0 {
			t.Error("something is spent under the rules of nobody")
		}
		take(t, b, "c2", func(g *rules.Given) { g.ID = "another" })
		says(t, b)
		spend(t, b, 7, 70, tally)
		if other := says(t, b, rules.Spending{Month: "2000-01", USD: 7, Tokens: 70}); other != name {
			t.Errorf("the ledger is called %q, then %q", name, other)
		}
		take(t, b, "c2", plain)
		if again := says(t, b, month); again != name {
			t.Errorf("the ledger is called %q, then %q", name, again)
		}
	})
}

// TestLedger_WhenNobodyIsTold counts for the limit all the same, and tells it at no later
// time either.
func TestLedger_WhenNobodyIsTold(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	synctest.Test(t, func(t *testing.T) {
		b := open(t, t.TempDir(), func() string { return "c1" })
		take(t, b, "c1", plain)
		spend(t, b, 2, 10, tally)
		take(t, b, "c1", func(g *rules.Given) { g.Rules.SpendingHidden = true })
		spend(t, b, 5, 10, tally)
		says(t, b)
		if got := b.Spent(); got != 7 {
			t.Errorf("%v is spent this month", got)
		}
		take(t, b, "c1", plain)
		says(t, b, rules.Spending{Month: "2000-01", USD: 2, Tokens: 10})
	})
}

func TestBook_TheLimitOfAMonth(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	synctest.Test(t, func(t *testing.T) {
		b := open(t, t.TempDir(), func() string { return "c1" })
		is := func(want bool, what string, change func(*rules.Given)) {
			t.Helper()
			take(t, b, "c1", change)
			if got := b.MonthIsSpent(b.Of(tally)); got != want {
				t.Errorf("%s: the month is spent: %t with %v", what, got, b.Spent())
			}
		}
		limited := func(g *rules.Given) { g.Rules.MonthCost = 5 }
		is(false, "before anything has run", limited)
		spend(t, b, 4.5, 10, tally)
		is(false, "just under it", limited)
		is(true, "with what other computers say", func(g *rules.Given) {
			limited(g)
			g.Elsewhere = rules.Spending{Month: "2000-01", USD: 0.5}
		})
		is(false, "with what they said of another month", func(g *rules.Given) {
			limited(g)
			g.Elsewhere = rules.Spending{Month: "1999-12", USD: 0.5}
		})
		spend(t, b, 0.5, 10, tally)
		is(true, "at the limit", limited)
		is(false, "without a limit", plain)
		take(t, b, "c1", limited)
		if b.MonthIsSpent(b.Of(tally).Without([]rules.Exception{{Rule: rules.RuleMonth}})) {
			t.Error("an exception does not count")
		}
		time.Sleep(31 * 24 * time.Hour)
		is(false, "in the next month", limited)
	})
}

func TestLedger_OnTheDisk(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	dir, joined := t.TempDir(), func() string { return "c1" }
	b := open(t, dir, joined)
	take(t, b, "c1", plain)
	spend(t, b, 2, 10, tally)
	name, path := b.Report("v1").Ledger, filepath.Join(dir, "spent.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := rules.Open(dir, joined)
	if err == nil || b.Given().Number != 4 {
		t.Errorf("with a broken ledger there are the rules number %d, and %v", b.Given().Number, err)
	}
	spend(t, b, 3, 10, tally)
	if got := b.Report("v1"); got.Ledger == name || len(got.Spent) != 1 || got.Spent[0].USD != 3 {
		t.Errorf("a new ledger says %+v, and the broken one was called %q", got, name)
	}

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := b.Spend(1, 1, tally); err == nil {
		t.Error("what was spent is not kept, and nobody hears of it")
	}
	if got := b.Spent(); got != 3 {
		t.Errorf("%v counts that is gone after a restart", got)
	}
}

func TestSpending_IsKept(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		of   rules.Spending
		kept bool
	}{
		{rules.Spending{Month: "2026-12", USD: 1, Tokens: 5, Unpriced: 5}, true},
		{rules.Spending{Month: "2025-12"}, true},
		{rules.Spending{Month: "2025-11"}, false},
		{rules.Spending{Month: "2027-01"}, true}, // where the clock is ahead
		{rules.Spending{Month: "2027-02"}, false},
		{rules.Spending{Month: "2026-1"}, false},
		{rules.Spending{Month: "2026-13"}, false},
		{rules.Spending{Month: "2026-12", USD: -1}, false},
		{rules.Spending{Month: "2026-12", USD: math.Inf(1)}, false},
		{rules.Spending{Month: "2026-12", Tokens: 1, Unpriced: 2}, false},
		{rules.Spending{Month: "2026-12", Tokens: -1, Unpriced: -1}, false},
	} {
		if got := tc.of.IsKept(now); got != tc.kept {
			t.Errorf("%+v is kept: %t", tc.of, got)
		}
	}
}
