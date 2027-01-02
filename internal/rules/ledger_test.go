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

func says(t *testing.T, b *rules.Book, computer string, want ...rules.Spending) (ledger string) {
	t.Helper()
	got := b.Report(computer, "v1")
	if got.Version != "v1" || got.Number != b.Given(computer).Number || (got.Ledger != "") != (len(want) > 0) || !reflect.DeepEqual(got.Spent, want) {
		t.Errorf("the computer says %+v, want %+v", got, want)
	}
	return got.Ledger
}

func plain(*rules.Given) {}

// TestLedger_CountsWorkUnderTheRules and no other, whichever agent did it.
func TestLedger_CountsWorkUnderTheRules(t *testing.T) {
	tally, notes := at(t, "git@github.com:acme/tally.git"), at(t, "git@github.com:acme/notes.git")
	synctest.Test(t, func(t *testing.T) { // whose clock stands at the first of January 2000
		b := open(t, t.TempDir(), func() []string { return []string{"c1"} })
		spend(t, b, 1, 10, tally)
		take(t, b, "c1", plain)
		says(t, b, "c1")
		spend(t, b, 1, 10, notes)
		spend(t, b, 1, 10)
		spend(t, b, 0, 0, tally)
		says(t, b, "c1")
		spend(t, b, 1.5, 100, notes, tally)
		spend(t, b, 0, 40, tally) // by an agent that does not say what it costs
		spend(t, b, 0.25, 7, tally)
		says(t, b, "c1", rules.Spending{Month: "2000-01", USD: 1.75, Tokens: 147, Unpriced: 40})

		time.Sleep(31 * 24 * time.Hour)
		spend(t, b, 3, 1, tally)
		says(t, b, "c1", rules.Spending{Month: "2000-01", USD: 1.75, Tokens: 147, Unpriced: 40}, rules.Spending{Month: "2000-02", USD: 3, Tokens: 1})
		time.Sleep(367 * 24 * time.Hour) // the second of February 2001
		spend(t, b, 4, 1, tally)
		says(t, b, "c1", rules.Spending{Month: "2000-02", USD: 3, Tokens: 1}, rules.Spending{Month: "2001-02", USD: 4, Tokens: 1})
	})
}

// TestLedger_IsOfOneOrganization and has the same name after a restart, and when the computer
// joins it again.
func TestLedger_IsOfOneOrganization(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	synctest.Test(t, func(t *testing.T) {
		dir, joined := t.TempDir(), "c1"
		b := open(t, dir, func() []string { return []string{joined} })
		take(t, b, "c1", plain)
		spend(t, b, 2, 10, tally)
		month := rules.Spending{Month: "2000-01", USD: 2, Tokens: 10}
		name := says(t, b, "c1", month)

		b = open(t, dir, func() []string { return []string{joined} })
		joined = "c2"
		if _, err := b.Leave(); err != nil {
			t.Fatal(err)
		}
		says(t, b, "c2")
		take(t, b, "c2", func(g *rules.Given) { g.ID = "another" })
		says(t, b, "c2")
		spend(t, b, 7, 70, tally)
		if other := says(t, b, "c2", rules.Spending{Month: "2000-01", USD: 7, Tokens: 70}); other != name {
			t.Errorf("the ledger is called %q, then %q", name, other)
		}
		take(t, b, "c2", plain)
		if again := says(t, b, "c2", month); again != name {
			t.Errorf("the ledger is called %q, then %q", name, again)
		}
	})
}

// TestLedger_OfTwoOrganizations has what each of them asks for, and says to neither what was
// used for the other.
func TestLedger_OfTwoOrganizations(t *testing.T) {
	tally, wheel := at(t, "git@github.com:acme/tally.git"), at(t, "git@github.com:guild/wheel.git")
	synctest.Test(t, func(t *testing.T) {
		b := open(t, t.TempDir(), func() []string { return []string{"c1", "c2"} })
		take(t, b, "c1", plain)
		take(t, b, "c2", func(g *rules.Given) { g.ID, g.Rules.Repositories = "guild", []string{"github.com/guild/*"} })
		spend(t, b, 2, 10, tally)
		spend(t, b, 7, 70, wheel)
		says(t, b, "c1", rules.Spending{Month: "2000-01", USD: 2, Tokens: 10})
		says(t, b, "c2", rules.Spending{Month: "2000-01", USD: 7, Tokens: 70})
	})
}

// TestLedger_WhenNobodyIsTold keeps nothing that could be told later either.
func TestLedger_WhenNobodyIsTold(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	synctest.Test(t, func(t *testing.T) {
		b := open(t, t.TempDir(), func() []string { return []string{"c1"} })
		take(t, b, "c1", plain)
		spend(t, b, 2, 10, tally)
		take(t, b, "c1", func(g *rules.Given) { g.Rules.SpendingHidden = true })
		spend(t, b, 5, 10, tally)
		says(t, b, "c1")
		take(t, b, "c1", plain)
		says(t, b, "c1", rules.Spending{Month: "2000-01", USD: 2, Tokens: 10})
	})
}

func TestLedger_OnTheDisk(t *testing.T) {
	tally := at(t, "git@github.com:acme/tally.git")
	dir, joined := t.TempDir(), func() []string { return []string{"c1"} }
	b := open(t, dir, joined)
	take(t, b, "c1", plain)
	spend(t, b, 2, 10, tally)
	name, path := b.Report("c1", "v1").Ledger, filepath.Join(dir, "spent.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := rules.Open(dir, joined, repositoryOf)
	if err == nil || b.Given("c1").Number != 4 {
		t.Errorf("with a broken ledger there are the rules number %d, and %v", b.Given("c1").Number, err)
	}
	spend(t, b, 3, 10, tally)
	if got := b.Report("c1", "v1"); got.Ledger == name || len(got.Spent) != 1 || got.Spent[0].USD != 3 {
		t.Errorf("a new ledger says %+v, and the broken one was called %q", got, name)
	}

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := b.Spend(1, 1, tally); err == nil {
		t.Error("what was spent is not kept, and nobody hears of it")
	}
	if got := b.Report("c1", "v1").Spent; len(got) != 1 || got[0].USD != 3 {
		t.Errorf("%+v counts that is gone after a restart", got)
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
